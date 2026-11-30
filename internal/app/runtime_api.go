package app

import (
	"context"
	"runtime"
	"time"

	"agenthand/internal/buildinfo"
	"agenthand/internal/config"
	"agenthand/internal/observability"
	toolmcp "agenthand/internal/tool/mcp"
	toolplugin "agenthand/internal/tool/plugin"
)

const runtimeAPISource = "agenthand-api"

// RuntimeStatus 返回面向桌面端与健康检查的基础运行状态。
func (r *Runtime) RuntimeStatus() Result {
	tools := r.ToolNames()
	return Result{
		"ok":                    true,
		"source":                runtimeAPISource,
		"service":               config.ServerName,
		"version":               buildinfo.Version,
		"os":                    runtime.GOOS,
		"arch":                  runtime.GOARCH,
		"host":                  r.cfg.Host,
		"port":                  r.cfg.Port,
		"agenthand_home":        r.cfg.AgentHandHome,
		"agenthand_default_dir": r.cfg.AgentHandDefaultDir,
		"path_model":            config.PathModel,
		"auth_enabled":          r.cfg.AuthRequired(),
		"browser_enabled":       r.cfg.BrowserEnabled,
		"recall_local":          true,
		"tunnel_mode":           string(r.cfg.TunnelMode),
		"started_at":            r.startedAt.Format(time.RFC3339),
		"tool_count":            len(tools),
		"tools":                 tools,
	}
}

// RuntimeAnalytics 返回工具调用聚合统计与 Go 运行资源指标。
func (r *Runtime) RuntimeAnalytics() Result {
	snapshot := r.observer.Snapshot()
	return Result{
		"ok":              true,
		"source":          runtimeAPISource,
		"started_at":      snapshot.StartedAt,
		"recent_capacity": snapshot.RecentCapacity,
		"window_calls":    snapshot.WindowCalls,
		"total_calls":     snapshot.TotalCalls,
		"total_errors":    snapshot.TotalErrors,
		"active_calls":    snapshot.ActiveCalls,
		"tool_stats":      snapshot.ToolStats,
		"recent_calls":    snapshot.RecentCalls,
		"process":         snapshot.Process,
	}
}

// RuntimeDiagnostics 返回只读诊断摘要。
func (r *Runtime) RuntimeDiagnostics() Result {
	return Result{
		"ok":           true,
		"source":       runtimeAPISource,
		"recent_calls": observability.ProjectDiagnostics(r.observer.RecentCalls()),
	}
}

// RuntimeOverview 返回扩展与核心能力的数量摘要，供桌面端「能力」页实时展示。
func (r *Runtime) RuntimeOverview() (Result, error) {
	tasks, err := r.taskTools.RuntimeOverview()
	if err != nil {
		return nil, err
	}
	skillCount, err := r.skills.RuntimeCount()
	if err != nil {
		return nil, err
	}
	pluginCount, pluginErr := r.plugins.RuntimeCount()
	recallStats, _ := r.recallStore.Stats()
	recallCount := 0
	if count, ok := recallStats["total_count"].(int); ok {
		recallCount = count
	}
	return Result{
		"ok":              true,
		"source":          runtimeAPISource,
		"tools_count":     len(r.toolNames),
		"browser_enabled": r.cfg.BrowserEnabled,
		"tasks":           tasks,
		"skills":          map[string]any{"count": skillCount},
		"plugins":         map[string]any{"count": pluginCount, "available": pluginErr == nil},
		"mcp":             map[string]any{"count": r.dynamicMCP.RuntimeCount()},
		"recall":          map[string]any{"count": recallCount, "store_dir": r.recallStore.Root()},
	}, nil
}

func (r *Runtime) RuntimeSkills() (Result, error) {
	return r.skills.RuntimeSkills()
}

func (r *Runtime) RuntimeSkill(skill string) (Result, error) {
	return r.skills.RuntimeSkill(skill)
}

func (r *Runtime) RuntimeSkillFiles(skill string) (Result, error) {
	return r.skills.RuntimeSkillFiles(skill)
}

func (r *Runtime) RuntimeSkillFile(skill, relativePath string) (Result, error) {
	return r.skills.RuntimeSkillFile(skill, relativePath)
}

func (r *Runtime) RuntimePlugins(_ context.Context) (Result, error) {
	result, err := r.plugins.RuntimeList()
	if err != nil {
		return nil, err
	}
	result["ok"] = true
	result["source"] = runtimeAPISource
	return result, nil
}

func (r *Runtime) RuntimePlugin(ctx context.Context, name string) (Result, error) {
	return r.runtimePluginManage(ctx, map[string]any{"action": "inspect", "name": name})
}

func (r *Runtime) runtimePluginManage(ctx context.Context, args map[string]any) (Result, error) {
	if err := r.validateToolArguments(toolplugin.ToolManage, args); err != nil {
		return nil, err
	}
	var request toolplugin.ManageRequest
	if err := decodeToolInput(toolplugin.ToolManage, args, &request); err != nil {
		return nil, err
	}
	result, err := r.plugins.Manage(ctx, request)
	if err != nil {
		return nil, err
	}
	result["ok"] = true
	result["source"] = runtimeAPISource
	return result, nil
}

func (r *Runtime) RuntimeTasks(status string, limit int) (Result, error) {
	return r.taskTools.RuntimeTasks(status, limit)
}

func (r *Runtime) RuntimeTask(id string) (Result, error) {
	return r.taskTools.RuntimeTask(id)
}

func (r *Runtime) RuntimeTaskDelete(id string) (Result, error) {
	return r.taskTools.RuntimeTaskDelete(id)
}

func (r *Runtime) RuntimeCapabilities(ctx context.Context, _ bool) (Result, error) {
	result, err := r.AgentHandContext(ctx)
	if err != nil {
		return nil, err
	}
	result["source"] = runtimeAPISource
	return result, nil
}

func (r *Runtime) RuntimeMCPServers(ctx context.Context) (Result, error) {
	return r.runtimeMCPManage(ctx, map[string]any{"action": "list"})
}

func (r *Runtime) RuntimeMCPServer(ctx context.Context, name string) (Result, error) {
	return r.runtimeMCPManage(ctx, map[string]any{"action": "inspect", "name": name})
}

func (r *Runtime) RuntimeMCPManage(ctx context.Context, args map[string]any) (Result, error) {
	return r.runtimeMCPManage(ctx, args)
}

func (r *Runtime) runtimeMCPManage(ctx context.Context, args map[string]any) (Result, error) {
	if err := r.validateToolArguments(toolmcp.ToolManage, args); err != nil {
		return nil, err
	}
	var request toolmcp.ManageRequest
	if err := decodeToolInput("mcp_manage", args, &request); err != nil {
		return nil, err
	}
	result, err := r.dynamicMCP.Manage(ctx, request)
	if err != nil {
		return nil, err
	}
	result["ok"] = true
	result["source"] = runtimeAPISource
	return result, nil
}
