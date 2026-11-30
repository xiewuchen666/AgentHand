package runtimeapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"agenthand/internal/app"
	"agenthand/internal/mcp/oauthclient"
)

// MethodAllowed 返回指定 Runtime API 路径是否允许当前 HTTP 方法。
func MethodAllowed(method, path string) bool {
	method = strings.ToUpper(strings.TrimSpace(method))
	cleanPath := strings.TrimSuffix(strings.TrimSpace(path), "/")
	if method == http.MethodGet {
		return true
	}
	if method == http.MethodDelete {
		_, ok := runtimeTaskID(cleanPath)
		return ok
	}
	return method == http.MethodPost && (cleanPath == "/internal/runtime/capabilities" || cleanPath == "/internal/runtime/mcp" || cleanPath == "/internal/runtime/mcp/oauth/callback")
}

// AllowHeader 返回指定路径对应的 Allow 响应头值。
func AllowHeader(path string) string {
	cleanPath := strings.TrimSuffix(strings.TrimSpace(path), "/")
	if _, ok := runtimeTaskID(cleanPath); ok {
		return "GET, DELETE"
	}
	if cleanPath == "/internal/runtime/capabilities" || cleanPath == "/internal/runtime/mcp" {
		return "GET, POST"
	}
	if cleanPath == "/internal/runtime/mcp/oauth/callback" {
		return "POST"
	}
	return "GET"
}

// Dispatch 负责 Runtime API 的路由分发与参数解析。
func Dispatch(ctx context.Context, runtime Runtime, request Request) (map[string]any, error) {
	method := strings.ToUpper(strings.TrimSpace(request.Method))
	path := strings.TrimSuffix(strings.TrimSpace(request.Path), "/")
	if !MethodAllowed(method, path) {
		return nil, &app.ToolError{Code: "NOT_FOUND", Message: "runtime API route not found", Category: "not_found"}
	}

	taskID, isTaskPath := runtimeTaskID(path)
	switch {
	case path == "/internal/runtime/status":
		return map[string]any(runtime.RuntimeStatus()), nil
	case path == "/internal/runtime/analytics":
		return map[string]any(runtime.RuntimeAnalytics()), nil
	case path == "/internal/runtime/overview":
		result, err := runtime.RuntimeOverview()
		return map[string]any(result), err
	case path == "/internal/runtime/diagnostics":
		diagnostics, ok := runtime.(DiagnosticsRuntime)
		if !ok {
			return nil, &app.ToolError{
				Code: "DIAGNOSTICS_UNSUPPORTED", Message: "runtime does not support diagnostics", Category: "not_found",
			}
		}
		return map[string]any(diagnostics.RuntimeDiagnostics()), nil
	case path == "/internal/runtime/capabilities":
		refresh := strings.EqualFold(request.queryValue("refresh"), "true") || method == http.MethodPost
		result, err := runtime.RuntimeCapabilities(ctx, refresh)
		return map[string]any(result), err
	case path == "/internal/runtime/skills":
		result, err := runtime.RuntimeSkills()
		return map[string]any(result), err
	case strings.HasPrefix(path, "/internal/runtime/skills/"):
		skill, filePath, action, ok := runtimeSkillRoute(path)
		if !ok {
			return nil, &app.ToolError{Code: "NOT_FOUND", Message: "runtime Skill API route not found", Category: "not_found"}
		}
		target := skill
		if exact := strings.TrimSpace(request.queryValue("skill_ref")); exact != "" {
			target = exact
		}
		switch action {
		case "detail":
			result, err := runtime.RuntimeSkill(target)
			return map[string]any(result), err
		case "files":
			result, err := runtime.RuntimeSkillFiles(target)
			return map[string]any(result), err
		case "file":
			result, err := runtime.RuntimeSkillFile(target, filePath)
			return map[string]any(result), err
		default:
			return nil, &app.ToolError{Code: "NOT_FOUND", Message: "runtime Skill API route not found", Category: "not_found"}
		}
	case path == "/internal/runtime/plugins":
		result, err := runtime.RuntimePlugins(ctx)
		return map[string]any(result), err
	case strings.HasPrefix(path, "/internal/runtime/plugins/"):
		name, ok := runtimePluginName(path)
		if !ok {
			return nil, &app.ToolError{Code: "PLUGIN_NAME_REQUIRED", Message: "Plugin name is required", Category: "validation"}
		}
		result, err := runtime.RuntimePlugin(ctx, name)
		return map[string]any(result), err
	case path == "/internal/runtime/tasks":
		status := strings.TrimSpace(request.queryValue("status"))
		limit := 0
		if rawLimit := strings.TrimSpace(request.queryValue("limit")); rawLimit != "" {
			parsed, err := strconv.Atoi(rawLimit)
			if err != nil || parsed < 0 {
				return nil, &app.ToolError{Code: "INVALID_ARGUMENT", Message: "limit must be a non-negative integer", Category: "validation"}
			}
			limit = parsed
		}
		result, err := runtime.RuntimeTasks(status, limit)
		return map[string]any(result), err
	case isTaskPath:
		if method == http.MethodDelete {
			result, err := runtime.RuntimeTaskDelete(taskID)
			return map[string]any(result), err
		}
		result, err := runtime.RuntimeTask(taskID)
		return map[string]any(result), err
	case path == "/internal/runtime/mcp/oauth/callback":
		oauthRuntime, ok := runtime.(MCPOAuthRuntime)
		if !ok {
			return nil, &app.ToolError{Code: "MCP_AUTH_UNSUPPORTED", Message: "Remote MCP OAuth is unavailable", Category: "not_found"}
		}
		var callback oauthclient.CallbackResult
		if err := decodeJSONBody(request.Body, &callback); err != nil {
			return nil, &app.ToolError{Code: "INVALID_ARGUMENT", Message: "invalid OAuth callback payload", Category: "validation"}
		}
		if err := oauthRuntime.RuntimeMCPOAuthCallback(ctx, callback); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case path == "/internal/runtime/mcp":
		if method == http.MethodPost {
			var payload map[string]any
			if err := decodeJSONBody(request.Body, &payload); err != nil {
				return nil, &app.ToolError{Code: "INVALID_ARGUMENT", Message: "invalid MCP manage request body", Category: "validation"}
			}
			result, err := runtime.RuntimeMCPManage(ctx, payload)
			return map[string]any(result), err
		}
		result, err := runtime.RuntimeMCPServers(ctx)
		return map[string]any(result), err
	case strings.HasPrefix(path, "/internal/runtime/mcp/"):
		name := strings.TrimSpace(strings.TrimPrefix(path, "/internal/runtime/mcp/"))
		if name == "" || strings.Contains(name, "/") {
			return nil, &app.ToolError{Code: "INVALID_ARGUMENT", Message: "invalid MCP server name", Category: "validation"}
		}
		result, err := runtime.RuntimeMCPServer(ctx, name)
		return map[string]any(result), err
	default:
		return nil, &app.ToolError{Code: "NOT_FOUND", Message: "runtime API route not found", Category: "not_found"}
	}
}

func decodeJSONBody(body []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func runtimeTaskID(path string) (string, bool) {
	const prefix = "/internal/runtime/tasks/"
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	id := strings.TrimSpace(strings.TrimPrefix(path, prefix))
	if id == "" || strings.Contains(id, "/") {
		return "", false
	}
	return id, true
}

func runtimePluginName(path string) (string, bool) {
	const prefix = "/internal/runtime/plugins/"
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	name := strings.TrimSpace(strings.TrimPrefix(path, prefix))
	if name == "" || strings.Contains(name, "/") {
		return "", false
	}
	return name, true
}

func runtimeSkillRoute(path string) (skill string, filePath string, action string, ok bool) {
	const prefix = "/internal/runtime/skills/"
	if !strings.HasPrefix(path, prefix) {
		return "", "", "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.SplitN(rest, "/", 3)
	skill = strings.TrimSpace(parts[0])
	if skill == "" {
		return "", "", "", false
	}
	if len(parts) == 1 {
		return skill, "", "detail", true
	}
	if parts[1] == "files" && len(parts) == 2 {
		return skill, "", "files", true
	}
	if parts[1] == "files" && len(parts) == 3 && strings.TrimSpace(parts[2]) != "" {
		return skill, parts[2], "file", true
	}
	return "", "", "", false
}
