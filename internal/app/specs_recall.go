package app

import (
	"context"

	toolrecall "agenthand/internal/tool/recall"
)

func recallToolSpecs() []ToolSpec {
	return []ToolSpec{
		{
			Name:        toolrecall.ToolRecallSearch,
			Contract:    recallToolContract,
			Title:       "Search local Recall memory",
			Description: "Search local AgentHand Recall Markdown documents and structured memory cards under ~/.agenthand/recall.",
			Annotations: readOnlyToolAnnotations(false),
			Handler: typedToolHandler(toolrecall.ToolRecallSearch, func(ctx context.Context, r *Runtime, request toolrecall.SearchRequest) (Result, error) {
				return r.recall.Search(ctx, request)
			}),
		},
		{
			Name:        toolrecall.ToolRecallRead,
			Contract:    recallToolContract,
			Title:       "Read local Recall entry",
			Description: "Read one Markdown document or memory card from the local Recall store by relative path.",
			Annotations: readOnlyToolAnnotations(false),
			Handler: typedToolHandler(toolrecall.ToolRecallRead, func(ctx context.Context, r *Runtime, request toolrecall.ReadRequest) (Result, error) {
				return r.recall.Read(ctx, request)
			}),
		},
		{
			Name:        toolrecall.ToolRecallWrite,
			Contract:    recallToolContract,
			Title:       "Write local Recall entry",
			Description: "Create, replace, append, patch, update facts, or delete Markdown documents and cards in the local Recall store.",
			Annotations: mutatingToolAnnotations(false, false),
			Handler: typedToolHandler(toolrecall.ToolRecallWrite, func(ctx context.Context, r *Runtime, request toolrecall.WriteRequest) (Result, error) {
				return r.recall.Write(ctx, request)
			}),
		},
		{
			Name:        toolrecall.ToolRecallMaintain,
			Contract:    recallToolContract,
			Title:       "Maintain local Recall store",
			Description: "List entries, run lint checks, or inspect local Recall store statistics.",
			Annotations: readOnlyToolAnnotations(false),
			Handler: typedToolHandler(toolrecall.ToolRecallMaintain, func(ctx context.Context, r *Runtime, request toolrecall.MaintainRequest) (Result, error) {
				return r.recall.Maintain(ctx, request)
			}),
		},
	}
}
