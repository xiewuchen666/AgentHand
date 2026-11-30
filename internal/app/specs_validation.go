package app

import (
	"encoding/json"
	"fmt"
	"sync"

	toolcontract "agenthand/internal/tool/contract"
)

var builtInInputValidators = struct {
	sync.Mutex
	bySchema map[string]*toolcontract.InputValidator
}{bySchema: map[string]*toolcontract.InputValidator{}}

func compileBuiltInInputValidator(schema map[string]any) (*toolcontract.InputValidator, error) {
	encoded, err := json.Marshal(schema)
	if err != nil {
		return nil, fmt.Errorf("encode built-in input schema: %w", err)
	}
	key := string(encoded)

	builtInInputValidators.Lock()
	defer builtInInputValidators.Unlock()
	if validator := builtInInputValidators.bySchema[key]; validator != nil {
		return validator, nil
	}
	validator, err := toolcontract.CompileInputSchema(schema)
	if err != nil {
		return nil, err
	}
	builtInInputValidators.bySchema[key] = validator
	return validator, nil
}
