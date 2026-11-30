package app

// buildToolSpecs 按固定顺序注册 AgentHand 全部 26 个 MCP 工具。
func buildToolSpecs() []ToolSpec {
	specs := make([]ToolSpec, 0, 26)
	specs = append(specs, contextToolSpecs()...)     // 2
	specs = append(specs, fileToolSpecs()...)        // 4
	specs = append(specs, commandToolSpecs()...)     // 3
	specs = append(specs, taskManageToolSpecs()...)  // 2
	specs = append(specs, skillToolSpecs()...)       // 1
	specs = append(specs, pluginToolSpecs()...)      // 1
	specs = append(specs, dynamicMCPToolSpecs()...)  // 4
	specs = append(specs, imageToolSpecs()...)       // 1
	specs = append(specs, recallToolSpecs()...)      // 4
	specs = append(specs, browserToolSpecs()...)     // 3
	specs = append(specs, publishToolSpecs()...)     // 1
	return specs
}

var (
	toolSpecs     = buildToolSpecs()
	toolSpecIndex = indexToolSpecs(toolSpecs)
)

func indexToolSpecs(specs []ToolSpec) map[string]ToolSpec {
	index := make(map[string]ToolSpec, len(specs))
	for _, spec := range specs {
		if spec.Name == "" {
			panic("tool spec name must not be empty")
		}
		if spec.Contract == nil {
			panic("tool spec contract must not be nil: " + spec.Name)
		}
		if spec.Handler == nil {
			panic("tool spec handler must not be nil: " + spec.Name)
		}
		if _, exists := index[spec.Name]; exists {
			panic("duplicate tool spec: " + spec.Name)
		}
		index[spec.Name] = spec
	}
	return index
}
