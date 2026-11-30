package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"agenthand/internal/config"
	"agenthand/internal/envstore"
	"agenthand/internal/observability"
	"agenthand/internal/taskstate"
	toolcontract "agenthand/internal/tool/contract"
	toolcore "agenthand/internal/tool/core"
	"agenthand/internal/workspace"
)

// Result 表示统一的结构化工具响应对象。
type Result = toolcore.Result

// Runtime 管理 AgentHand 的全部本地工具服务、状态与生命周期。
type Runtime struct {
	cfg            config.Config
	toolNames      []string
	toolValidators map[string]*toolcontract.InputValidator
	ws             *workspace.Workspace
	envs           *envstore.Store
	tasks          *taskstate.Store
	observer       *observability.Recorder
	tracing        *observability.Tracing
	startedAt      time.Time
	lifecycleMu    sync.RWMutex
	commandCtx     context.Context
	commandCancel  context.CancelFunc
	closing        bool
	closeOnce      sync.Once
	closeErr       error
}

// NewRuntime 初始化 AgentHand 运行时并编译所有可用工具的输入契约。
func NewRuntime(cfg config.Config) (*Runtime, error) {
	toolNames, toolValidators, err := compileAvailableToolContracts(cfg)
	if err != nil {
		return nil, fmt.Errorf("initialize tool contracts: %w", err)
	}
	ws, err := workspace.New(cfg.AgentHandDefaultDir)
	if err != nil {
		return nil, err
	}
	envs, err := envstore.New(cfg.AgentHandHome)
	if err != nil {
		return nil, err
	}
	tasks, err := taskstate.New(filepath.Join(cfg.AgentHandHome, "tasks"))
	if err != nil {
		return nil, err
	}
	commandCtx, commandCancel := context.WithCancel(context.Background())
	return &Runtime{
		cfg:            cfg,
		toolNames:      toolNames,
		toolValidators: toolValidators,
		ws:             ws,
		envs:           envs,
		tasks:          tasks,
		observer:       observability.NewRecorder(observability.DefaultRecentCapacity),
		tracing:        observability.NewTracing(nil),
		startedAt:      time.Now().UTC(),
		commandCtx:     commandCtx,
		commandCancel:  commandCancel,
	}, nil
}

func (r *Runtime) Config() config.Config           { return r.cfg }
func (r *Runtime) Workspace() *workspace.Workspace { return r.ws }

// Close 优雅停止运行中的全部子服务并释放资源。
func (r *Runtime) Close() error {
	if r == nil {
		return nil
	}
	r.closeOnce.Do(func() {
		r.lifecycleMu.Lock()
		r.closing = true
		commandCancel := r.commandCancel
		r.lifecycleMu.Unlock()
		if commandCancel != nil {
			commandCancel()
		}
	})
	return r.closeErr
}

func (r *Runtime) ToolNames() []string {
	return append([]string(nil), r.toolNames...)
}

func (r *Runtime) ToolDefinitions() []ToolDefinition {
	definitions := make([]ToolDefinition, 0, len(r.toolNames))
	for _, name := range r.toolNames {
		definition, _ := toolDefinitionForConfig(name, r.cfg)
		definitions = append(definitions, definition)
	}
	return definitions
}

func (r *Runtime) ToolDefinition(name string) (ToolDefinition, bool) {
	if _, available := r.toolValidators[name]; !available {
		return ToolDefinition{}, false
	}
	return toolDefinitionForConfig(name, r.cfg)
}

// Call 执行参数校验、调用追踪与目标工具处理器。
func (r *Runtime) Call(ctx context.Context, name string, args map[string]any) (result Result, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	startedAt := time.Now()
	r.observer.BeginTool()
	source := observability.SourceFromContext(ctx)
	parentCtx := ctx
	ctx, span := r.tracing.StartTool(ctx, source)
	defer span.End()
	ctx = observability.WithExecution(ctx, startedAt)
	defer r.observeToolCall(parentCtx, ctx, name, startedAt, &err)

	if args == nil {
		args = map[string]any{}
	}
	if err = r.validateToolArguments(name, args); err != nil {
		return nil, err
	}
	spec, ok := toolSpecByName(name)
	if !ok || spec.Handler == nil {
		err = toolErrorDetails("UNKNOWN_TOOL", "tool has no handler", "validation", map[string]any{"tool": name})
		return nil, err
	}
	result, err = spec.Handler(ctx, r, args)
	return result, err
}

func (r *Runtime) validateToolArguments(name string, args map[string]any) error {
	validator, available := r.toolValidators[name]
	if !available {
		return toolErrorDetails("UNKNOWN_TOOL", "tool is not available", "validation", map[string]any{"tool": name})
	}
	if args == nil {
		args = map[string]any{}
	}
	if err := validator.Validate(args); err != nil {
		return toolErrorDetails(
			"INVALID_ARGUMENT",
			"tool arguments do not match the declared input schema",
			"validation",
			map[string]any{"tool": name, "reason": toolcontract.CompactValidationError(err)},
		)
	}
	return nil
}
