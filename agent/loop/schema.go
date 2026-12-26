package agent

import (
	"encoding/json"
	"sort"

	"github.com/jack-barr3tt/donna/shared/tools"
)

const (
	kindPlan      = "plan"
	kindDone      = "done"
	kindQuestions = "questions"
)

type schemaOpts struct {
	maxPlanCalls int
	maxQuestions int
	tools        []tools.Tool
}

func turnSchema(opt schemaOpts) map[string]any {
	kinds := []any{kindQuestions, kindDone}
	if len(opt.tools) > 0 {
		kinds = []any{kindPlan, kindQuestions, kindDone}
	}

	maxCalls := opt.maxPlanCalls
	if maxCalls <= 0 {
		maxCalls = 10
	}

	maxQuestions := opt.maxQuestions
	if maxQuestions <= 0 {
		maxQuestions = 4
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
				"items":    callItemSchema(opt.tools),
				"minItems": 1,
				"maxItems": maxCalls,
			},
			"summary": map[string]any{
				"type": []any{"string", "null"},
			},
			"questions": map[string]any{
				"type":     []any{"array", "null"},
				"items":    questionItemSchema(),
				"minItems": 1,
				"maxItems": maxQuestions,
			},
		},
		"required":             []any{"kind", "calls", "summary", "questions"},
		"additionalProperties": false,
	}
}

func questionItemSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":     map[string]any{"type": "string"},
			"prompt": map[string]any{"type": "string"},
			"kind": map[string]any{
				"type": "string",
				"enum": []any{"single_choice", "multi_choice", "date", "datetime", "confirm", "free_text"},
			},
			"options": map[string]any{
				"type": []any{"array", "null"},
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":    map[string]any{"type": "string"},
						"label": map[string]any{"type": "string"},
						"url":   map[string]any{"type": []any{"string", "null"}},
					},
					"required":             []any{"id", "label", "url"},
					"additionalProperties": false,
				},
			},
		},
		"required":             []any{"id", "prompt", "kind", "options"},
		"additionalProperties": false,
	}
}

func callItemSchema(listed []tools.Tool) map[string]any {
	tools := append([]tools.Tool(nil), listed...)
	sort.Slice(tools, func(i, j int) bool {
		if tools[i].Server == tools[j].Server {
			return tools[i].Name < tools[j].Name
		}

		return tools[i].Server < tools[j].Server
	})

	var variants []any
	for _, tool := range tools {
		variants = append(variants, toolCallSchema(tool))
	}

	if len(variants) == 0 {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"server":    map[string]any{"type": "string"},
				"tool":      map[string]any{"type": "string"},
				"arguments": map[string]any{"type": "string"},
				"summary":   map[string]any{"type": "string"},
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

func toolCallSchema(tool tools.Tool) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"server":    map[string]any{"type": "string", "enum": []any{tool.Server}},
			"tool":      map[string]any{"type": "string", "enum": []any{tool.Name}},
			"arguments": map[string]any{"type": "string"},
			"summary":   map[string]any{"type": "string"},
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
