package app

import (
	"agenthand/internal/config"
	toolbrowser "agenthand/internal/tool/browser"
	toolcommand "agenthand/internal/tool/command"
	toolfile "agenthand/internal/tool/file"
	toolmcp "agenthand/internal/tool/mcp"
	toolmedia "agenthand/internal/tool/media"
	toolplugin "agenthand/internal/tool/plugin"
	toolrecall "agenthand/internal/tool/recall"
	toolskill "agenthand/internal/tool/skill"
	tooltask "agenthand/internal/tool/task"
)

func staticToolContract(
	name string,
	input func(string) (map[string]any, bool),
	output func(string) (map[string]any, bool),
) (ToolContract, bool) {
	inputSchema, ok := input(name)
	if !ok {
		return ToolContract{}, false
	}
	outputSchema, ok := output(name)
	if !ok {
		return ToolContract{}, false
	}
	return ToolContract{InputSchema: inputSchema, OutputSchema: outputSchema}, true
}

func fileToolContract(name string, _ config.Config) (ToolContract, bool) {
	return staticToolContract(name, toolfile.InputSchema, toolfile.OutputSchema)
}

func commandToolContract(name string, _ config.Config) (ToolContract, bool) {
	return staticToolContract(name, toolcommand.InputSchema, toolcommand.OutputSchema)
}

func taskToolContract(name string, cfg config.Config) (ToolContract, bool) {
	inputSchema, ok := tooltask.InputSchema(name, cfg)
	if !ok {
		return ToolContract{}, false
	}
	outputSchema, ok := tooltask.OutputSchema(name, cfg)
	if !ok {
		return ToolContract{}, false
	}
	return ToolContract{InputSchema: inputSchema, OutputSchema: outputSchema}, true
}

func skillToolContract(name string, _ config.Config) (ToolContract, bool) {
	return staticToolContract(name, toolskill.InputSchema, toolskill.OutputSchema)
}

func pluginToolContract(name string, _ config.Config) (ToolContract, bool) {
	return staticToolContract(name, toolplugin.InputSchema, toolplugin.OutputSchema)
}

func mcpToolContract(name string, _ config.Config) (ToolContract, bool) {
	return staticToolContract(name, toolmcp.InputSchema, toolmcp.OutputSchema)
}

func mediaToolContract(name string, _ config.Config) (ToolContract, bool) {
	return staticToolContract(name, toolmedia.InputSchema, toolmedia.OutputSchema)
}

func browserToolContract(name string, _ config.Config) (ToolContract, bool) {
	return staticToolContract(name, toolbrowser.InputSchema, toolbrowser.OutputSchema)
}

func recallToolContract(name string, _ config.Config) (ToolContract, bool) {
	return staticToolContract(name, toolrecall.InputSchema, toolrecall.OutputSchema)
}
