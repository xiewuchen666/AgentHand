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

type capabilityCommonSkillItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	File        string `json:"file"`
	SkillRef    string `json:"skill_ref"`
	SourceType  string `json:"source_type"`
}

type capabilityCommonSkillIndex struct {
	Root      string                      `json:"root"`
	Total     int                         `json:"total"`
	Truncated bool                        `json:"truncated"`
	Items     []capabilityCommonSkillItem `json:"items"`
}

type workspaceContextRequest struct {
	Workdir string `json:"workdir,omitempty"`
}

type workspaceSkillItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	File        string `json:"file"`
	SkillRef    string `json:"skill_ref"`
	SourceType  string `json:"source_type"`
}

type workspaceContextResult struct {
	Workdir         string                   `json:"workdir"`
	WorkspaceRoot   string                   `json:"workspace_root"`
	Instructions    []agentinstructions.File `json:"instructions"`
	WorkspaceSkills []workspaceSkillItem     `json:"workspace_skills"`
	Warnings        []capabilityWarning      `json:"warnings"`
}

func contextToolSpecs() []ToolSpec {
	return []ToolSpec{
		{
			Name:        "agenthand_context",
			Title:       "AgentHand context",
			Description: "Return structured AgentHand bootstrap context including available capabilities, managed Skills, common Skills, dynamic MCP servers, local Recall summary, and stable operating rules.",
			Contract:    contextToolContract,
			Annotations: readOnlyToolAnnotations(false),
			Handler: func(ctx context.Context, r *Runtime, _ map[string]any) (Result, error) {
				return r.AgentHandContext(ctx)
			},
		},
		{
			Name:        "workspace_context",
			Title:       "Workspace context",
			Description: "Read the current workspace AGENTS.md inheritance chain and workspace-local Skill index. Call before project operations, after switching workspaces, or when workspace rules may have changed. workdir selection is request-local and does not change command defaults.",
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
					"runtime":       map[string]any{"type": "object"},
					"capabilities":  map[string]any{"type": "object"},
					"tools":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"skills":        map[string]any{"type": "array"},
					"common_skills": map[string]any{"type": "array"},
					"mcp_servers":   map[string]any{"type": "array"},
					"recall":        map[string]any{"type": "object"},
					"rules":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"warnings":      map[string]any{"type": "array"},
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

// AgentHandContext 返回当前设备的引导上下文、可用扩展与本地 Recall 摘要。
func (r *Runtime) AgentHandContext(_ context.Context) (Result, error) {
	hostname, _ := os.Hostname()
	warnings := []capabilityWarning{}

	managedSkills := []any{}
	if r.skills != nil {
		if items, err := r.skills.CapabilityItems(); err == nil {
			for _, item := range items {
				managedSkills = append(managedSkills, item)
			}
		} else {
			warnings = append(warnings, capabilityWarning{Source: "skills", Message: "受管 Skill 索引加载失败。"})
		}
	}

	commonSkills := []capabilityCommonSkillItem{}
	if commonIdx, err := commonSkillCapabilityIndex(); err == nil && commonIdx != nil {
		commonSkills = commonIdx.Items
		if commonIdx.Truncated {
			warnings = append(warnings, capabilityWarning{Source: "common_skills", Message: "~/.agents/skills 数量超过索引上限，仅返回前 50 项。"})
		}
	}

	mcpServers := []any{}
	if r.dynamicMCP != nil {
		for _, srv := range r.dynamicMCP.CapabilityItems() {
			mcpServers = append(mcpServers, srv)
		}
	}

	recallSummary := map[string]any{"enabled": true}
	if r.recallStore != nil {
		if stats, err := r.recallStore.Stats(); err == nil {
			recallSummary = stats
			recallSummary["enabled"] = true
		}
	}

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
		"tools":         r.ToolNames(),
		"skills":        managedSkills,
		"common_skills": commonSkills,
		"mcp_servers":   mcpServers,
		"recall":        recallSummary,
		"rules": []string{
			"先调用 workspace_context 读取当前项目的 AGENTS.md 规则和工作区 Skill 再执行项目级操作。",
			"相对路径默认以 ~/AgentHand 为基准；绝对路径按本机规则解析。",
			"长期记忆直接存储在本地 ~/.agenthand/recall，可使用 recall_search/recall_read/recall_write/recall_maintain 管理。",
			"执行多步骤复杂任务时先调用 task_create 创建可恢复任务，并通过 task_manage 记录进度检查点。",
		},
		"warnings": warnings,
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

	warnings := []capabilityWarning{}
	workspaceSkills := []workspaceSkillItem{}
	skillIndex, skillErr := scanWorkspaceFilesystemSkills(instructions.WorkspaceRoot)
	if skillErr != nil {
		warnings = append(warnings, capabilityWarning{Source: "workspace_skills", Message: "工作区 Skill 索引暂不可用。"})
	} else {
		workspaceSkills = make([]workspaceSkillItem, 0, len(skillIndex.Items))
		for _, item := range skillIndex.Items {
			skillRef, _, refErr := r.skills.WorkspaceSkillRef(instructions.WorkspaceRoot, item.Name)
			if refErr != nil {
				warnings = append(warnings, capabilityWarning{Source: "workspace_skills", Message: "工作区 Skill 引用生成失败：" + item.Name})
				continue
			}
			workspaceSkills = append(workspaceSkills, workspaceSkillItem{
				Name:        item.Name,
				Description: item.Description,
				File:        skillRef + "/SKILL.md",
				SkillRef:    skillRef,
				SourceType:  "workspace",
			})
		}
		if skillIndex.Truncated {
			warnings = append(warnings, capabilityWarning{Source: "workspace_skills", Message: "工作区 Skill 数量超过索引上限，仅返回稳定排序后的前 50 项。"})
		}
	}

	value := workspaceContextResult{
		Workdir:         instructions.Workdir,
		WorkspaceRoot:   instructions.WorkspaceRoot,
		Instructions:    instructions.Files,
		WorkspaceSkills: workspaceSkills,
		Warnings:        warnings,
	}
	var result Result
	if err := remarshal(value, &result); err != nil {
		return nil, err
	}
	return result, nil
}
