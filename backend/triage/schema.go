package triage

import (
	"encoding/json"
	"fmt"

	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/integrations"
)

// PlanSchema builds the JSON Schema sent to the model from enabled action types.
func PlanSchema(reg *integrations.Registry, limits config.Triage) (map[string]any, error) {
	if reg == nil {
		return nil, fmt.Errorf("registry is required")
	}
	actionItems, err := actionOneOf(reg)
	if err != nil {
		return nil, err
	}
	maxActions := limits.MaxActionsPerPlan
	if maxActions <= 0 {
		maxActions = 10
	}
	maxQuestions := limits.MaxQuestionsPerRound
	if maxQuestions <= 0 {
		maxQuestions = 4
	}
	schema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"summary", "interpretation", "confidence", "actions", "clarifications"},
		"properties": map[string]any{
			"summary":        map[string]any{"type": "string"},
			"interpretation": map[string]any{"type": "string"},
			"confidence":     map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"actions": map[string]any{
				"type":     "array",
				"maxItems": maxActions,
				"items":    actionItems,
			},
			"clarifications": map[string]any{
				"type":     "array",
				"maxItems": maxQuestions,
				"items":    clarificationSchema(),
			},
		},
	}
	return jsonValue(schema)
}

func jsonValue(schema map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(schema)
	if err != nil {
		return nil, fmt.Errorf("encode schema: %w", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode schema: %w", err)
	}
	return out, nil
}

func actionOneOf(reg *integrations.Registry) (map[string]any, error) {
	actions := reg.Actions()
	if len(actions) == 0 {
		return map[string]any{"type": "object"}, nil
	}
	oneOf := make([]any, 0, len(actions))
	for _, at := range actions {
		params, err := schemaObject(at.Params)
		if err != nil {
			return nil, fmt.Errorf("action %s params: %w", at.Name, err)
		}
		oneOf = append(oneOf, map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"id", "type", "confidence", "rationale", "params"},
			"properties": map[string]any{
				"id":         map[string]any{"type": "string", "pattern": "^a[1-9][0-9]*$"},
				"type":       map[string]any{"const": at.Name},
				"confidence": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
				"rationale":  map[string]any{"type": "string"},
				"params":     params,
			},
		})
	}
	if len(oneOf) == 1 {
		return oneOf[0].(map[string]any), nil
	}
	return map[string]any{"oneOf": oneOf}, nil
}

func clarificationSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"id", "prompt", "kind"},
		"properties": map[string]any{
			"id":     map[string]any{"type": "string"},
			"prompt": map[string]any{"type": "string"},
			"kind": map[string]any{
				"type": "string",
				"enum": []string{"single_choice", "multi_choice", "date", "datetime", "confirm", "free_text"},
			},
			"options": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"id", "label"},
					"properties": map[string]any{
						"id":    map[string]any{"type": "string"},
						"label": map[string]any{"type": "string"},
						"url":   map[string]any{"type": "string"},
					},
				},
			},
		},
	}
}

func schemaObject(raw json.RawMessage) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{"type": "object"}, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SchemaJSON returns the plan schema as compact JSON for the prompt.
func SchemaJSON(schema map[string]any) (string, error) {
	b, err := json.Marshal(schema)
	if err != nil {
		return "", fmt.Errorf("encode plan schema: %w", err)
	}
	return string(b), nil
}
