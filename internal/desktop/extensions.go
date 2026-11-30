package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"agenthand/internal/recallstore"
)

// RecallItemSummary 表示桌面端展示的单条本地 Recall 记忆摘要。
type RecallItemSummary struct {
	Path      string   `json:"path"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	SizeBytes int      `json:"size_bytes"`
	UpdatedAt string   `json:"updated_at"`
}

// SkillItemSummary 表示桌面端展示的受管 Skill 摘要。
type SkillItemSummary struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	SourceType  string `json:"source_type,omitempty"`
	PluginName  string `json:"plugin_name,omitempty"`
}

// PluginItemSummary 表示桌面端展示的已安装 Plugin 摘要。
type PluginItemSummary struct {
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// MCPServerSummary 表示桌面端展示的动态外部 MCP 服务摘要。
type MCPServerSummary struct {
	Name      string `json:"name"`
	Transport string `json:"transport,omitempty"`
	Enabled   bool   `json:"enabled"`
	Status    string `json:"status,omitempty"`
}

// TaskItemSummary 表示桌面端展示的可恢复本地任务摘要。
type TaskItemSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Summary   string `json:"summary,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// ExtensionDetails 聚合展示能力页中全部 5 类扩展与记忆明细。
type ExtensionDetails struct {
	Recall     []RecallItemSummary `json:"recall"`
	Skills     []SkillItemSummary  `json:"skills"`
	Plugins    []PluginItemSummary `json:"plugins"`
	MCPServers []MCPServerSummary  `json:"mcp_servers"`
	Tasks      []TaskItemSummary   `json:"tasks"`
}

// GetExtensionDetails 实时查询本地 Recall、Skills、Plugins、动态 MCP 与本地任务明细。
func (m *Manager) GetExtensionDetails(ctx context.Context) ExtensionDetails {
	details := ExtensionDetails{
		Recall:     []RecallItemSummary{},
		Skills:     []SkillItemSummary{},
		Plugins:    []PluginItemSummary{},
		MCPServers: []MCPServerSummary{},
		Tasks:      []TaskItemSummary{},
	}

	m.mu.RLock()
	cfg := m.cfg
	rt := m.rt
	m.mu.RUnlock()

	// Recall 直接读取磁盘目录，即使 MCP 服务暂时停止也能浏览与维护本地记忆。
	if store, err := recallstore.New(filepath.Join(cfg.AgentHandHome, "recall")); err == nil {
		if items, listErr := store.List("", 100); listErr == nil {
			for _, item := range items {
				details.Recall = append(details.Recall, RecallItemSummary{
					Path:      item.Path,
					Kind:      string(item.Kind),
					Title:     item.Title,
					Tags:      item.Tags,
					SizeBytes: item.SizeBytes,
					UpdatedAt: item.UpdatedAt,
				})
			}
		}
	}

	if rt == nil {
		return details
	}
	if ctx == nil {
		ctx = context.Background()
	}

	// 受管 Skills
	if res, err := rt.RuntimeSkills(); err == nil {
		var payload struct {
			Skills []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				SourceType  string `json:"source_type"`
				PluginName  string `json:"plugin_name"`
			} `json:"skills"`
		}
		if remarshalJSON(res, &payload) {
			for _, s := range payload.Skills {
				details.Skills = append(details.Skills, SkillItemSummary{
					Name:        s.Name,
					Description: s.Description,
					SourceType:  s.SourceType,
					PluginName:  s.PluginName,
				})
			}
		}
	}

	// 已安装 Plugins
	if res, err := rt.RuntimePlugins(ctx); err == nil {
		var payload struct {
			Plugins []struct {
				Name        string `json:"name"`
				Version     string `json:"version"`
				Description string `json:"description"`
				Enabled     bool   `json:"enabled"`
			} `json:"plugins"`
		}
		if remarshalJSON(res, &payload) {
			for _, p := range payload.Plugins {
				details.Plugins = append(details.Plugins, PluginItemSummary{
					Name:        p.Name,
					Version:     p.Version,
					Description: p.Description,
					Enabled:     p.Enabled,
				})
			}
		}
	}

	// 动态外部 MCP
	if res, err := rt.RuntimeMCPServers(ctx); err == nil {
		var payload struct {
			Servers []struct {
				Name      string `json:"name"`
				Transport string `json:"transport"`
				Enabled   bool   `json:"enabled"`
				Status    string `json:"status"`
			} `json:"servers"`
		}
		if remarshalJSON(res, &payload) {
			for _, srv := range payload.Servers {
				details.MCPServers = append(details.MCPServers, MCPServerSummary{
					Name:      srv.Name,
					Transport: srv.Transport,
					Enabled:   srv.Enabled,
					Status:    srv.Status,
				})
			}
		}
	}

	// 本地任务
	if res, err := rt.RuntimeTasks("", 50); err == nil {
		var payload struct {
			Tasks []struct {
				ID        string `json:"id"`
				Title     string `json:"title"`
				Status    string `json:"status"`
				Summary   string `json:"summary"`
				UpdatedAt string `json:"updated_at"`
			} `json:"tasks"`
		}
		if remarshalJSON(res, &payload) {
			for _, t := range payload.Tasks {
				details.Tasks = append(details.Tasks, TaskItemSummary{
					ID:        t.ID,
					Title:     t.Title,
					Status:    t.Status,
					Summary:   t.Summary,
					UpdatedAt: t.UpdatedAt,
				})
			}
		}
	}

	return details
}

// DeleteRecallEntry 删除单条本地 Recall 记忆文件。
func (m *Manager) DeleteRecallEntry(path string) error {
	m.mu.RLock()
	homeDir := m.cfg.AgentHandHome
	m.mu.RUnlock()

	store, err := recallstore.New(filepath.Join(homeDir, "recall"))
	if err != nil {
		return wrapUserError(err)
	}
	_, err = store.Write(recallstore.WriteInput{
		Action: "delete",
		Path:   strings.TrimSpace(path),
	})
	return wrapUserError(err)
}

// DeleteTask 删除一条本地可恢复任务记录。
func (m *Manager) DeleteTask(id string) error {
	m.mu.RLock()
	rt := m.rt
	m.mu.RUnlock()
	if rt == nil {
		return errors.New("服务尚未运行，暂时无法删除任务记录。")
	}
	_, err := rt.RuntimeTaskDelete(strings.TrimSpace(id))
	return wrapUserError(err)
}

func remarshalJSON(src any, dst any) bool {
	data, err := json.Marshal(src)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, dst) == nil
}
