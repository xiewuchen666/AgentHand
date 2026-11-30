package runtimeapi

import (
	"context"
	"encoding/json"
	"net/url"

	"agenthand/internal/app"
	"agenthand/internal/mcp/oauthclient"
)

// Runtime 定义 HTTP Runtime API 与桌面端共享的内部运行时接口。
type Runtime interface {
	RuntimeStatus() app.Result
	RuntimeAnalytics() app.Result
	RuntimeOverview() (app.Result, error)
	RuntimeSkills() (app.Result, error)
	RuntimeSkill(skill string) (app.Result, error)
	RuntimeSkillFiles(skill string) (app.Result, error)
	RuntimeSkillFile(skill, path string) (app.Result, error)
	RuntimePlugins(context.Context) (app.Result, error)
	RuntimePlugin(context.Context, string) (app.Result, error)
	RuntimeTasks(status string, limit int) (app.Result, error)
	RuntimeTask(id string) (app.Result, error)
	RuntimeTaskDelete(id string) (app.Result, error)
	RuntimeCapabilities(context.Context, bool) (app.Result, error)
	RuntimeMCPServers(context.Context) (app.Result, error)
	RuntimeMCPServer(context.Context, string) (app.Result, error)
	RuntimeMCPManage(context.Context, map[string]any) (app.Result, error)
}

// DiagnosticsRuntime 提供只读诊断摘要接口。
type DiagnosticsRuntime interface {
	RuntimeDiagnostics() app.Result
}

// MCPOAuthRuntime 提供外部 Remote MCP OAuth 回调接收接口。
type MCPOAuthRuntime interface {
	RuntimeMCPOAuthCallback(context.Context, oauthclient.CallbackResult) error
}

// Request 是传输无关的 Runtime API 请求封装。
type Request struct {
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Query  url.Values      `json:"query,omitempty"`
	Body   json.RawMessage `json:"body,omitempty"`
}

func (r Request) queryValue(key string) string {
	if r.Query == nil {
		return ""
	}
	return r.Query.Get(key)
}
