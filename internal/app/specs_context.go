package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"agenthand/internal/agentinstructions"
	"agenthand/internal/buildinfo"
	"agenthand/internal/config"
)

type capabilityWarning struct {
	Source  string `json:"source"`
	Message string `json:"message"`
}

type workspaceContextRequest struct {
	Workdir string `json:"workdir,omitempty"`
}

type workspaceContextResult struct {
	Workdir         string                   `json:"workdir"`
	WorkspaceRoot   string                   `json:"workspace_root"`
	Instructions    []agentinstructions.File `json:"instructions"`
	WorkspaceSkills []map[string]any         `json:"workspace_skills"`
	Warnings        []capabilityWarning      `json:"warnings"`
}

func contextToolSpecs() []ToolSpec {
	return []ToolSpec{
		{
			Name:        "agenthand_context",
			Title:       "AgentHand context",
			Description: "Return structured AgentHand bootstrap context including available capabilities, integrations, rules, and local Recall summary.",
			Contract:    contextToolContract,
			Annotations: readOnlyToolAnnotations(false),
			Handler: func(ctx context.Context, r *Runtime, _ map[string]any) (Result, error) {
				return r.AgentHandContext(ctx)
			},
		},
		{
			Name:        "workspace_context",
			Title:       "Workspace context",
			Description: "Read the current workspace AGENTS.md inheritance chain and workspace-local Skill index. Call before project operations, after switching workspaces, or when workspace rules may have changed.",
			Contract:    contextToolContract,
			Annotations: readOnlyToolAnnotations(false),
			Handler: typedToolHandler("workspace_context", func(ctx context.Context, r *Runtime, request workspaceContextRequest) (Result, error) {
				return r.workspaceContext(ctx, request.Workdir)
			}),
		},
	}
}

func contextToolContract(name string, _ config.Config) (ToolContract, bool) {
	switch name {
	case "agenthand_context":
		return ToolContract{
			InputSchema: map[string]any{
				"type":                 "object",
				"properties":           map[string]any{},
				"additionalProperties": false,
			},
			OutputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"runtime":      map[string]any{"type": "object"},
					"capabilities": map[string]any{"type": "object"},
					"tools":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"skills":       map[string]any{"type": "array"},
					"mcp_servers":  map[string]any{"type": "array"},
					"rules":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"warnings":     map[string]any{"type": "array"},
				},
				"required": []any{"runtime", "capabilities", "tools", "rules"},
			},
		}, true
	case "workspace_context":
		return ToolContract{
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workdir": map[string]any{
						"type":        "string",
						"description": "Optional host directory path; defaults to ~/AgentHand.",
					},
				},
				"additionalProperties": false,
			},
			OutputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workdir":          map[string]any{"type": "string"},
					"workspace_root":   map[string]any{"type": "string"},
					"instructions":     map[string]any{"type": "array"},
					"workspace_skills": map[string]any{"type": "array"},
					"warnings":         map[string]any{"type": "array"},
				},
				"required": []any{"workdir", "workspace_root", "instructions", "workspace_skills", "warnings"},
			},
		}, true
	default:
		return ToolContract{}, false
	}
}

// AgentHandContext 返回当前设备的引导上下文与能力概览。
func (r *Runtime) AgentHandContext(_ context.Context) (Result, error) {
	hostname, _ := os.Hostname()
	return Result{
		"runtime": map[string]any{
			"name":        config.ServerName,
			"version":     buildinfo.Version,
			"os":          runtime.GOOS,
			"arch":        runtime.GOARCH,
			"hostname":    hostname,
			"home":        r.cfg.AgentHandHome,
			"default_dir": r.cfg.AgentHandDefaultDir,
			"path_model":  config.PathModel,
		},
		"capabilities": map[string]any{
			"browser_enabled": r.cfg.BrowserEnabled,
			"recall_local":    true,
			"tunnel_mode":     string(r.cfg.TunnelMode),
		},
		"tools":       r.ToolNames(),
		"skills":      []any{},
		"mcp_servers": []any{},
		"rules": []string{
			"先调用 workspace_context 读取当前项目的 AGENTS.md 规则再做项目级修改。",
			"相对路径默认以 ~/AgentHand 为基准；绝对路径按本机规则解析。",
		},
		"warnings": []any{},
	}, nil
}

func (r *Runtime) workspaceContext(ctx context.Context, workdir string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resolved, err := r.ws.ResolveExisting(workdir)
	if err != nil {
		return nil, toolErrorDetails("INVALID_ARGUMENT", "workspace workdir must resolve to an existing host directory", "validation", map[string]any{"workdir": workdir})
	}
	info, err := os.Stat(resolved.Abs)
	if err != nil || !info.IsDir() {
		return nil, toolErrorDetails("INVALID_ARGUMENT", "workspace workdir must be a directory", "validation", map[string]any{"workdir": workdir})
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	instructions, err := agentinstructions.Load(ctx, agentinstructions.Options{
		Home:       filepath.Join(home, ".agenthand"),
		DefaultDir: r.ws.Root(),
		Workdir:    resolved.Abs,
	})
	if err != nil {
		return nil, err
	}

	value := workspaceContextResult{
		Workdir:         instructions.Workdir,
		WorkspaceRoot:   instructions.WorkspaceRoot,
		Instructions:    instructions.Files,
		WorkspaceSkills: []map[string]any{},
		Warnings:        []capabilityWarning{},
	}
	var result Result
	if err := remarshal(value, &result); err != nil {
		return nil, err
	}
	return result, nil
}
