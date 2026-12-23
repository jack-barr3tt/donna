package inference

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/packages/respjson"
)

const listModelsTimeout = 15 * time.Second

// ListedModel is one model ID from a models API, with an optional vision hint.
type ListedModel struct {
	ID     string
	Vision *bool
}

// ListModels returns model IDs from baseURL's models API.
func ListModels(ctx context.Context, baseURL, apiKey string) ([]ListedModel, error) {
	if strings.TrimSpace(baseURL) == "" {
		return nil, fmt.Errorf("base_url is required")
	}

	sdk := newSDK(baseURL, apiKey, listModelsTimeout)
	pager := sdk.Models.ListAutoPaging(ctx)

	var out []ListedModel

	for pager.Next() {
		model := pager.Current()
		if strings.TrimSpace(model.ID) == "" {
			continue
		}

		out = append(out, ListedModel{ID: model.ID, Vision: visionHint(model)})
	}

	if err := pager.Err(); err != nil {
		return nil, wrapUnavailable(fmt.Errorf("list models: %w", err))
	}

	if out == nil {
		out = []ListedModel{}
	}

	return out, nil
}

func visionHint(model openai.Model) *bool {
	if v, ok := extraBool(model.JSON.ExtraFields, "vision"); ok {
		return &v
	}

	if caps, ok := extraObject(model.JSON.ExtraFields, "capabilities"); ok {
		if v, ok := caps["vision"].(bool); ok {
			return &v
		}
	}

	if arch, ok := extraObject(model.JSON.ExtraFields, "architecture"); ok {
		if mods, ok := arch["input_modalities"].([]any); ok {
			hasImage := false

			for _, mod := range mods {
				if s, ok := mod.(string); ok && strings.EqualFold(s, "image") {
					hasImage = true
					break
				}
			}

			return &hasImage
		}
	}

	return nil
}

func extraBool(fields map[string]respjson.Field, key string) (bool, bool) {
	field, ok := fields[key]
	if !ok || field.Raw() == "" || field.Raw() == "null" {
		return false, false
	}

	var v bool
	if err := json.Unmarshal([]byte(field.Raw()), &v); err != nil {
		return false, false
	}

	return v, true
}

func extraObject(fields map[string]respjson.Field, key string) (map[string]any, bool) {
	field, ok := fields[key]
	if !ok || field.Raw() == "" || field.Raw() == "null" {
		return nil, false
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(field.Raw()), &obj); err != nil {
		return nil, false
	}

	return obj, true
}

func modelIDs(models []ListedModel) []string {
	ids := make([]string, 0, len(models))
	for _, model := range models {
		ids = append(ids, model.ID)
	}

	return ids
}
