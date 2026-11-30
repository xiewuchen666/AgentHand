package app

import (
	"context"
	"runtime"
	"time"

	"agenthand/internal/buildinfo"
	"agenthand/internal/config"
)

// RuntimeStatus 返回面向桌面端与健康检查的基础运行状态。
func (r *Runtime) RuntimeStatus() Result {
	return Result{
		"ok":             true,
		"name":           config.ServerName,
		"version":        buildinfo.Version,
		"os":             runtime.GOOS,
		"arch":           runtime.GOARCH,
		"host":           r.cfg.Host,
		"port":           r.cfg.Port,
		"tool_count":     len(r.toolNames),
		"browser_enabled": r.cfg.BrowserEnabled,
		"tunnel_mode":    string(r.cfg.TunnelMode),
		"started_at":     r.startedAt.Format(time.RFC3339),
	}
}

// RuntimeAnalytics 返回工具调用聚合统计与 Go 运行资源指标。
func (r *Runtime) RuntimeAnalytics() Result {
	snapshot := r.observer.Snapshot()
	var result Result
	if err := remarshal(snapshot, &result); err != nil {
		return Result{"error": err.Error()}
	}
	return result
}

// RuntimeDiagnostics 返回只读诊断摘要。
func (r *Runtime) RuntimeDiagnostics() Result {
	return Result{
		"status":    r.RuntimeStatus(),
		"analytics": r.RuntimeAnalytics(),
	}
}

// RuntimeOverview 返回扩展与核心能力的数量摘要。
func (r *Runtime) RuntimeOverview() (Result, error) {
	return Result{
		"tools_count":       len(r.toolNames),
		"skills_count":      0,
		"plugins_count":     0,
		"mcp_servers_count": 0,
		"browser_enabled":   r.cfg.BrowserEnabled,
	}, nil
}

func (r *Runtime) RuntimeCapabilities(_ context.Context, _ bool) (Result, error) {
	return Result{
		"tools":           r.ToolNames(),
		"browser_enabled": r.cfg.BrowserEnabled,
		"recall_local":    true,
	}, nil
}

func (r *Runtime) RuntimeSkills() (Result, error) {
	return Result{"skills": []any{}}, nil
}

func (r *Runtime) RuntimeSkill(_ string) (Result, error) {
	return nil, toolError("NOT_FOUND", "skill service not initialized yet", "not_found")
}

func (r *Runtime) RuntimeSkillFiles(_ string) (Result, error) {
	return nil, toolError("NOT_FOUND", "skill service not initialized yet", "not_found")
}

func (r *Runtime) RuntimeSkillFile(_, _ string) (Result, error) {
	return nil, toolError("NOT_FOUND", "skill service not initialized yet", "not_found")
}

func (r *Runtime) RuntimePlugins(_ context.Context) (Result, error) {
	return Result{"plugins": []any{}}, nil
}

func (r *Runtime) RuntimePlugin(_ context.Context, _ string) (Result, error) {
	return nil, toolError("NOT_FOUND", "plugin service not initialized yet", "not_found")
}

func (r *Runtime) RuntimeTasks(_ string, _ int) (Result, error) {
	return Result{"tasks": []any{}}, nil
}

func (r *Runtime) RuntimeTask(_ string) (Result, error) {
	return nil, toolError("NOT_FOUND", "task not found", "not_found")
}

func (r *Runtime) RuntimeTaskDelete(_ string) (Result, error) {
	return nil, toolError("NOT_FOUND", "task not found", "not_found")
}

func (r *Runtime) RuntimeMCPServers(_ context.Context) (Result, error) {
	return Result{"servers": []any{}}, nil
}

func (r *Runtime) RuntimeMCPServer(_ context.Context, _ string) (Result, error) {
	return nil, toolError("NOT_FOUND", "dynamic MCP server not found", "not_found")
}

func (r *Runtime) RuntimeMCPManage(_ context.Context, _ map[string]any) (Result, error) {
	return nil, toolError("NOT_IMPLEMENTED", "dynamic MCP service will be enabled in Phase 2", "runtime")
}
