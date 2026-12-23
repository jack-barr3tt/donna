package agent

import (
	"encoding/json"
	"sort"

	"github.com/jack-barr3tt/donna/backend/tools"
)

const (
	kindCalls = "calls"
	kindPlan  = "plan"
	kindDone  = "done"
)

type schemaOpts struct {
	allowCalls   bool
	maxPureCalls int
	maxPlanCalls int
	tools        []tools.Tool
}

func turnSchema(opt schemaOpts) map[string]any {
	pure, impure := splitTools(opt.tools)

	kinds := []any{kindDone}
	if opt.allowCalls && len(pure) > 0 {
		kinds = append([]any{kindCalls}, kinds...)
	}

	if len(impure) > 0 {
		if opt.allowCalls && len(pure) > 0 {
			kinds = []any{kindCalls, kindPlan, kindDone}
		} else {
			kinds = []any{kindPlan, kindDone}
		}
	}

	callItems := callItemSchema(pure, impure, opt.allowCalls)

	maxCalls := opt.maxPlanCalls
	if opt.allowCalls && opt.maxPureCalls > maxCalls {
		maxCalls = opt.maxPureCalls
	}

	if maxCalls <= 0 {
		maxCalls = 10
	}

	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"kind": map[string]any{
				"type": "string",
				"enum": kinds,
			},
			"calls": map[string]any{
				"type":     []any{"array", "null"},
				"items":    callItems,
				"minItems": 1,
				"maxItems": maxCalls,
			},
			"summary": map[string]any{
				"type": []any{"string", "null"},
			},
		},
		"required":             []any{"kind", "calls", "summary"},
		"additionalProperties": false,
	}
}

func splitTools(listed []tools.Tool) (pure, impure []tools.Tool) {
	for _, tool := range listed {
		if tool.Access == tools.AccessPure {
			pure = append(pure, tool)
			continue
		}

		impure = append(impure, tool)
	}

	sort.Slice(pure, func(i, j int) bool {
		if pure[i].Server == pure[j].Server {
			return pure[i].Name < pure[j].Name
		}

		return pure[i].Server < pure[j].Server
	})
	sort.Slice(impure, func(i, j int) bool {
		if impure[i].Server == impure[j].Server {
			return impure[i].Name < impure[j].Name
		}

		return impure[i].Server < impure[j].Server
	})

	return pure, impure
}

func callItemSchema(pure, impure []tools.Tool, allowPure bool) map[string]any {
	var variants []any

	if allowPure {
		for _, tool := range pure {
			variants = append(variants, toolCallSchema(tool, false))
		}
	}

	for _, tool := range impure {
		variants = append(variants, toolCallSchema(tool, true))
	}

	if len(variants) == 0 {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"server":    map[string]any{"type": "string"},
				"tool":      map[string]any{"type": "string"},
				"arguments": map[string]any{"type": "string"},
				"summary":   map[string]any{"type": []any{"string", "null"}},
			},
			"required":             []any{"server", "tool", "arguments", "summary"},
			"additionalProperties": false,
		}
	}

	if len(variants) == 1 {
		return variants[0].(map[string]any)
	}

	return map[string]any{"anyOf": variants}
}

func toolCallSchema(tool tools.Tool, plan bool) map[string]any {
	summary := map[string]any{"type": "null"}
	if plan {
		summary = map[string]any{"type": "string"}
	}

	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"server":    map[string]any{"type": "string", "enum": []any{tool.Server}},
			"tool":      map[string]any{"type": "string", "enum": []any{tool.Name}},
			"arguments": map[string]any{"type": "string"},
			"summary":   summary,
		},
		"required":             []any{"server", "tool", "arguments", "summary"},
		"additionalProperties": false,
	}
}

func schemaKinds(schema map[string]any) []string {
	props, _ := schema["properties"].(map[string]any)
	kind, _ := props["kind"].(map[string]any)
	raw, _ := kind["enum"].([]any)

	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}

	return out
}

func schemaJSONValue(schema map[string]any) string {
	b, err := json.Marshal(schema)
	if err != nil {
		return "{}"
	}

	return string(b)
}
