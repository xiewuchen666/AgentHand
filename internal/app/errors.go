package app

import toolcore "agenthand/internal/tool/core"

// ToolError 统一表示结构化工具错误。
type ToolError = toolcore.ToolError

func toolError(code, message, category string) *ToolError {
	return toolcore.NewError(code, message, category)
}

func toolErrorDetails(code, message, category string, details map[string]any) *ToolError {
	return toolcore.NewErrorDetails(code, message, category, details)
}

func toolErrorCause(code, message, category string, details map[string]any, cause error) *ToolError {
	return toolcore.NewErrorCause(code, message, category, details, cause)
}
