package recall

import (
	"context"
	"fmt"
	"strings"

	"agenthand/internal/recallstore"
	toolcontract "agenthand/internal/tool/contract"
	toolcore "agenthand/internal/tool/core"
)

type Result = toolcore.Result

const (
	ToolRecallSearch   = "recall_search"
	ToolRecallRead     = "recall_read"
	ToolRecallWrite    = "recall_write"
	ToolRecallMaintain = "recall_maintain"
)

type SearchRequest struct {
	Query      string `json:"query"`
	Kind       string `json:"kind,omitempty"`
	MaxResults *int   `json:"max_results,omitempty"`
}

type ReadRequest struct {
	Path       string `json:"path"`
	IncludeRaw bool   `json:"include_raw,omitempty"`
}

type WriteRequest struct {
	Target          string         `json:"target,omitempty"`
	Action          string         `json:"action"`
	DryRun          *bool          `json:"dry_run,omitempty"`
	Path            string         `json:"path"`
	Content         string         `json:"content,omitempty"`
	Title           string         `json:"title,omitempty"`
	Summary         string         `json:"summary,omitempty"`
	Overwrite       *bool          `json:"overwrite,omitempty"`
	Old             string         `json:"old,omitempty"`
	New             string         `json:"new,omitempty"`
	Facts           map[string]any `json:"facts,omitempty"`
	AppendIfMissing bool           `json:"append_if_missing,omitempty"`
	Type            string         `json:"type,omitempty"`
	Scope           string         `json:"scope,omitempty"`
	Project         string         `json:"project,omitempty"`
	Source          string         `json:"source,omitempty"`
	Confidence      string         `json:"confidence,omitempty"`
	Status          string         `json:"status,omitempty"`
	Tags            []string       `json:"tags,omitempty"`
}

type MaintainRequest struct {
	Action      string `json:"action"`
	Prefix      string `json:"prefix,omitempty"`
	MaxEntries  *int   `json:"max_entries,omitempty"`
	MaxFindings *int   `json:"max_findings,omitempty"`
}

// Service 将本地 recallstore 暴露为 4 个结构化 MCP 工具。
type Service struct {
	store *recallstore.Store
}

func New(store *recallstore.Store) *Service {
	return &Service{store: store}
}

func (s *Service) Search(_ context.Context, req SearchRequest) (Result, error) {
	if s == nil || s.store == nil {
		return nil, toolcore.NewError("RECALL_UNAVAILABLE", "local recall store is not initialized", "runtime")
	}
	maxResults := recallstore.DefaultMaxResult
	if req.MaxResults != nil {
		maxResults = *req.MaxResults
	}
	kind := recallstore.Kind(strings.ToLower(strings.TrimSpace(req.Kind)))
	if kind == "" {
		kind = recallstore.KindAll
	}
	hits, err := s.store.Search(req.Query, kind, maxResults)
	if err != nil {
		return nil, toolcore.NewError("RECALL_SEARCH_FAILED", err.Error(), "validation")
	}
	return Result{
		"query":     req.Query,
		"kind":      string(kind),
		"count":     len(hits),
		"hits":      hits,
		"store_dir": s.store.Root(),
	}, nil
}

func (s *Service) Read(_ context.Context, req ReadRequest) (Result, error) {
	if s == nil || s.store == nil {
		return nil, toolcore.NewError("RECALL_UNAVAILABLE", "local recall store is not initialized", "runtime")
	}
	entry, err := s.store.Read(req.Path, req.IncludeRaw)
	if err != nil {
		return nil, toolcore.NewError("RECALL_NOT_FOUND", err.Error(), "not_found")
	}
	return Result{
		"entry":     entry,
		"store_dir": s.store.Root(),
	}, nil
}

func (s *Service) Write(_ context.Context, req WriteRequest) (Result, error) {
	if s == nil || s.store == nil {
		return nil, toolcore.NewError("RECALL_UNAVAILABLE", "local recall store is not initialized", "runtime")
	}
	facts := map[string]string{}
	for k, v := range req.Facts {
		facts[k] = fmt.Sprint(v)
	}
	overwrite := false
	if req.Overwrite != nil {
		overwrite = *req.Overwrite
	}
	dryRun := false
	if req.DryRun != nil {
		dryRun = *req.DryRun
	}
	target := recallstore.Kind(strings.ToLower(strings.TrimSpace(req.Target)))
	res, err := s.store.Write(recallstore.WriteInput{
		Target:          target,
		Action:          req.Action,
		Path:            req.Path,
		Content:         req.Content,
		Old:             req.Old,
		New:             req.New,
		Facts:           facts,
		Overwrite:       overwrite,
		DryRun:          dryRun,
		AppendIfMissing: req.AppendIfMissing,
		Meta: recallstore.CardMeta{
			Title:      req.Title,
			Summary:    req.Summary,
			Type:       req.Type,
			Scope:      req.Scope,
			Project:    req.Project,
			Source:     req.Source,
			Confidence: req.Confidence,
			Status:     req.Status,
			Tags:       req.Tags,
		},
	})
	if err != nil {
		return nil, toolcore.NewError("RECALL_WRITE_FAILED", err.Error(), "validation")
	}
	return Result{
		"result":    res,
		"store_dir": s.store.Root(),
	}, nil
}

func (s *Service) Maintain(_ context.Context, req MaintainRequest) (Result, error) {
	if s == nil || s.store == nil {
		return nil, toolcore.NewError("RECALL_UNAVAILABLE", "local recall store is not initialized", "runtime")
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "list":
		maxEntries := 100
		if req.MaxEntries != nil {
			maxEntries = *req.MaxEntries
		}
		items, err := s.store.List(req.Prefix, maxEntries)
		if err != nil {
			return nil, toolcore.NewError("RECALL_LIST_FAILED", err.Error(), "runtime")
		}
		return Result{"action": "list", "count": len(items), "entries": items, "store_dir": s.store.Root()}, nil
	case "lint":
		maxFindings := 50
		if req.MaxFindings != nil {
			maxFindings = *req.MaxFindings
		}
		findings, checked, err := s.store.Lint(maxFindings)
		if err != nil {
			return nil, toolcore.NewError("RECALL_LINT_FAILED", err.Error(), "runtime")
		}
		return Result{"action": "lint", "checked": checked, "finding_count": len(findings), "findings": findings, "store_dir": s.store.Root()}, nil
	case "stats":
		stats, err := s.store.Stats()
		if err != nil {
			return nil, toolcore.NewError("RECALL_STATS_FAILED", err.Error(), "runtime")
		}
		stats["action"] = "stats"
		return Result(stats), nil
	default:
		return nil, toolcore.NewErrorDetails("INVALID_ACTION", "unsupported recall_maintain action", "validation", map[string]any{
			"action":  req.Action,
			"allowed": []string{"list", "lint", "stats"},
		})
	}
}

// InputSchema 返回 4 个本地 Recall 工具的 JSON Schema。
func InputSchema(name string) (map[string]any, bool) {
	str := toolcontract.String
	switch name {
	case ToolRecallSearch:
		return toolcontract.InputObject(map[string]any{
			"query":       str("Search keywords or phrase."),
			"kind":        map[string]any{"type": "string", "enum": []string{"all", "markdown", "card"}, "description": "Filter by recall entry kind."},
			"max_results": toolcontract.BoundedInteger("Maximum hits to return (1-100).", 1, 100),
		}, "query"), true
	case ToolRecallRead:
		return toolcontract.InputObject(map[string]any{
			"path":        str("Relative path under ~/.agenthand/recall (e.g. cards/prefs/dev.md or docs/notes.md)."),
			"include_raw": map[string]any{"type": "boolean", "description": "Include raw file text with frontmatter."},
		}, "path"), true
	case ToolRecallWrite:
		return toolcontract.InputObject(map[string]any{
			"target":            map[string]any{"type": "string", "enum": []string{"markdown", "card"}, "description": "Entry kind."},
			"action":            map[string]any{"type": "string", "enum": []string{"create", "replace", "append", "patch", "update_fact", "delete"}, "description": "Write action."},
			"path":              str("Relative recall path."),
			"content":           str("Markdown body content."),
			"title":             str("Entry title."),
			"summary":           str("Short summary for card metadata."),
			"old":               str("Existing substring for patch."),
			"new":               str("Replacement text for patch."),
			"overwrite":         map[string]any{"type": "boolean", "description": "Allow create to overwrite an existing file."},
			"dry_run":           map[string]any{"type": "boolean", "description": "Preview change without modifying disk."},
			"append_if_missing": map[string]any{"type": "boolean", "description": "Create file if append target does not exist."},
			"facts":             toolcontract.OpenObject("Structured key/value facts stored in card frontmatter."),
			"type":              str("Card type (e.g. preference, project, troubleshooting)."),
			"scope":             str("Card scope (e.g. global, project, device)."),
			"project":           str("Optional project identifier."),
			"source":            str("Optional source note."),
			"confidence":        str("Confidence level."),
			"status":            str("Card status (e.g. active, archived)."),
			"tags":              map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Tags for search filtering."},
		}, "action", "path"), true
	case ToolRecallMaintain:
		return toolcontract.InputObject(map[string]any{
			"action":       map[string]any{"type": "string", "enum": []string{"list", "lint", "stats"}, "description": "Maintenance action."},
			"prefix":       str("Optional path prefix filter for list."),
			"max_entries":  toolcontract.BoundedInteger("Max entries returned by list.", 1, 500),
			"max_findings": toolcontract.BoundedInteger("Max findings returned by lint.", 1, 200),
		}, "action"), true
	default:
		return nil, false
	}
}

// OutputSchema 返回 4 个本地 Recall 工具的输出 Schema。
func OutputSchema(name string) (map[string]any, bool) {
	switch name {
	case ToolRecallSearch:
		return toolcontract.OutputObject(map[string]any{
			"query":     toolcontract.String("Executed search query."),
			"kind":      toolcontract.String("Filter kind."),
			"count":     toolcontract.Integer("Hit count."),
			"hits":      toolcontract.ObjectArray("Ranked search hits."),
			"store_dir": toolcontract.String("Local recall directory."),
		}), true
	case ToolRecallRead:
		return toolcontract.OutputObject(map[string]any{
			"entry":     toolcontract.OpenObject("Recall entry content and metadata."),
			"store_dir": toolcontract.String("Local recall directory."),
		}), true
	case ToolRecallWrite:
		return toolcontract.OutputObject(map[string]any{
			"result":    toolcontract.OpenObject("Write result summary."),
			"store_dir": toolcontract.String("Local recall directory."),
		}), true
	case ToolRecallMaintain:
		return toolcontract.OutputObject(map[string]any{
			"action":        toolcontract.String("Completed maintenance action."),
			"store_dir":     toolcontract.String("Local recall directory."),
			"count":         toolcontract.Integer("Returned entry count."),
			"entries":       toolcontract.ObjectArray("Listed entries."),
			"checked":       toolcontract.Integer("Checked file count for lint."),
			"finding_count": toolcontract.Integer("Lint findings count."),
			"findings":      toolcontract.ObjectArray("Lint findings."),
			"total_count":   toolcontract.Integer("Total entries in recall store."),
		}), true
	default:
		return nil, false
	}
}
