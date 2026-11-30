package app

// buildToolSpecs 统一管理工具公开顺序和能力分组。
// Phase 1 注册核心上下文工具，Phase 2 依次接入其余 24 个工具能力域。
func buildToolSpecs() []ToolSpec {
	specs := make([]ToolSpec, 0, 26)
	specs = append(specs, contextToolSpecs()...)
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
