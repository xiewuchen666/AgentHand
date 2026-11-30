package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"agenthand/internal/config"
	"agenthand/internal/envstore"
	mcpclient "agenthand/internal/mcp/client"
	"agenthand/internal/observability"
	pluginruntime "agenthand/internal/plugin"
	"agenthand/internal/recallstore"
	"agenthand/internal/taskstate"
	toolbrowser "agenthand/internal/tool/browser"
	toolcommand "agenthand/internal/tool/command"
	toolcontract "agenthand/internal/tool/contract"
	toolcore "agenthand/internal/tool/core"
	toolfile "agenthand/internal/tool/file"
	toolmcp "agenthand/internal/tool/mcp"
	toolmedia "agenthand/internal/tool/media"
	toolplugin "agenthand/internal/tool/plugin"
	toolrecall "agenthand/internal/tool/recall"
	toolskill "agenthand/internal/tool/skill"
	tooltask "agenthand/internal/tool/task"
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
	skills         *toolskill.Service
	command        *toolcommand.Service
	files          *toolfile.Service
	dynamicMCP     *toolmcp.Service
	plugins        *toolplugin.Service
	media          *toolmedia.Service
	browser        *toolbrowser.Service
	recallStore    *recallstore.Store
	recall         *toolrecall.Service
	taskTools      *tooltask.Service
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

// NewRuntime 初始化 AgentHand 运行时并编译全部可用工具契约。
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
	pluginManager, err := pluginruntime.NewManager(cfg.AgentHandHome)
	if err != nil {
		return nil, err
	}
	skills, err := toolskill.New(cfg, ws, envs, pluginManager)
	if err != nil {
		return nil, err
	}
	mcpClients, err := mcpclient.NewManager(cfg.AgentHandHome, envs)
	if err != nil {
		return nil, err
	}
	tasks, err := taskstate.New(filepath.Join(cfg.AgentHandHome, "tasks"))
	if err != nil {
		_ = mcpClients.Close()
		return nil, err
	}
	recallStore, err := recallstore.New(filepath.Join(cfg.AgentHandHome, "recall"))
	if err != nil {
		_ = mcpClients.Close()
		return nil, err
	}

	commandCtx, commandCancel := context.WithCancel(context.Background())
	runtime := &Runtime{
		cfg:            cfg,
		toolNames:      toolNames,
		toolValidators: toolValidators,
		ws:             ws,
		skills:         skills,
		recallStore:    recallStore,
		observer:       observability.NewRecorder(observability.DefaultRecentCapacity),
		tracing:        observability.NewTracing(nil),
		startedAt:      time.Now().UTC(),
		commandCtx:     commandCtx,
		commandCancel:  commandCancel,
	}

	runtime.command = toolcommand.New(
		func() config.Config { return runtime.cfg },
		ws,
		envs,
		func(ctx context.Context, skillRef string) (toolcommand.SkillLease, error) {
			resolved, release, acquireErr := skills.Acquire(ctx, skillRef)
			if acquireErr != nil {
				return toolcommand.SkillLease{}, acquireErr
			}
			var envScope *envstore.Scope
			skillDataDir := ""
			runtimeEnv := map[string]string(nil)
			switch resolved.SourceType {
			case "managed":
				scope := envstore.Scope{Kind: envstore.ScopeSkill, Name: resolved.Name}
				envScope = &scope
				skillDataDir, acquireErr = config.SkillDataDir(cfg, resolved.Name)
				if acquireErr != nil {
					release()
					return toolcommand.SkillLease{}, fmt.Errorf("resolve managed Skill data directory: %w", acquireErr)
				}
			case "plugin":
				scope := envstore.Scope{Kind: envstore.ScopePluginSkill, Plugin: resolved.PluginName, Name: resolved.Name}
				envScope = &scope
				skillDataDir, acquireErr = config.PluginSkillDataDir(cfg, resolved.PluginName, resolved.Name)
				if acquireErr != nil {
					release()
					return toolcommand.SkillLease{}, fmt.Errorf("resolve Plugin Skill data directory: %w", acquireErr)
				}
				pluginDataDir, dataErr := pluginManager.EnsureDataDir(resolved.PluginName)
				if dataErr != nil {
					release()
					return toolcommand.SkillLease{}, fmt.Errorf("prepare Plugin data directory: %w", dataErr)
				}
				runtimeEnv = map[string]string{config.PluginDataDirEnvKey: pluginDataDir}
			}
			return toolcommand.SkillLease{
				Name: resolved.Name, Root: resolved.Root, EnvScope: envScope,
				SkillDataDir: skillDataDir, RuntimeEnv: runtimeEnv, Release: release,
			}, nil
		},
		runtime.commandExecutionContext,
	)

	runtime.files = toolfile.New(ws, skills.ResolveResource, runtime.command.CommandEnv)
	runtime.dynamicMCP = toolmcp.New(mcpClients, envs)
	if err := runtime.configureMCPOAuthCallbacks(); err != nil {
		_ = runtime.dynamicMCP.Close()
		commandCancel()
		return nil, err
	}
	runtime.plugins = toolplugin.New(cfg, pluginManager, mcpClients, envs, ws)
	if err := runtime.plugins.ReconcileMCP(); err != nil {
		_ = runtime.dynamicMCP.Close()
		commandCancel()
		return nil, fmt.Errorf("initialize Plugin MCP runtime: %w", err)
	}
	runtime.media = toolmedia.New(cfg, ws, runtime.command.InternalCommandEnv)
	runtime.browser = toolbrowser.New(
		toolbrowser.Config{
			AgentHandHome:    cfg.AgentHandHome,
			ExecutablePath:   cfg.BrowserExecutablePath,
			CDPURL:           cfg.BrowserCDPURL,
			ReuseExistingCDP: cfg.BrowserReuseExistingCDP,
		},
		runtime.media.PublishBrowserScreenshot,
	)
	runtime.recall = toolrecall.New(recallStore)
	runtime.taskTools = tooltask.New(func() config.Config { return runtime.cfg }, tasks)
	return runtime, nil
}

func (r *Runtime) Config() config.Config           { return r.cfg }
func (r *Runtime) Workspace() *workspace.Workspace { return r.ws }

// Close 优雅关闭所有运行中的子服务、会话与进程树。
func (r *Runtime) Close() error {
	if r == nil {
		return nil
	}
	r.closeOnce.Do(func() {
		var closeErrors []error
		r.lifecycleMu.Lock()
		r.closing = true
		commandCancel := r.commandCancel
		r.lifecycleMu.Unlock()

		// 先停止新的命令预约并等待正在启动的进程离开建立窗口，避免关闭竞态。
		if r.command != nil {
			r.command.BeginClose()
			if err := r.command.WaitForStarts(); err != nil {
				closeErrors = append(closeErrors, err)
			}
		}
		if commandCancel != nil {
			commandCancel()
		}
		if r.browser != nil {
			if err := r.browser.Close(); err != nil {
				closeErrors = append(closeErrors, fmt.Errorf("close browser runtime: %w", err))
			}
		}
		if r.command != nil {
			if err := r.command.Close(); err != nil {
				closeErrors = append(closeErrors, err)
			}
		}
		if r.dynamicMCP != nil {
			if err := r.dynamicMCP.Close(); err != nil {
				closeErrors = append(closeErrors, fmt.Errorf("close dynamic MCP clients: %w", err))
			}
		}
		if r.plugins != nil {
			r.plugins.ReleaseMCPLeases()
		}
		r.closeErr = errors.Join(closeErrors...)
	})
	return r.closeErr
}

func (r *Runtime) commandExecutionContext() (context.Context, error) {
	r.lifecycleMu.RLock()
	defer r.lifecycleMu.RUnlock()
	if r.closing || r.commandCtx == nil {
		return nil, toolError("RUNTIME_CLOSING", "AgentHand runtime is shutting down", "runtime")
	}
	return r.commandCtx, nil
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

// Call 执行参数校验、调用观测与目标工具处理器。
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
