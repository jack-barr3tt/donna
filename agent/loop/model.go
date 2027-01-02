package agent

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/agent/loop/prompts"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/tools"
)

const (
	promptNameAgent  = "agent"
	promptNameRepair = "repair"
)

// ChatFunc returns the live chat client for the next model call.
type ChatFunc func() inference.Chat

type modelCall struct {
	raw       string
	reasoning string
	latency   time.Duration
}

func callModel(ctx context.Context, chat inference.Chat, messages []inference.Message, schema map[string]any) (modelCall, error) {
	start := time.Now()

	raw, reasoning, _, err := chat.Plan(ctx, messages, schema)
	if err != nil {
		return modelCall{}, err
	}

	return modelCall{raw: raw, reasoning: reasoning, latency: time.Since(start)}, nil
}

func renderAgentPrompt(schema map[string]any, listed, recommended []tools.Tool) (text, version string, err error) {
	toolsData := make([]prompts.Tool, 0, len(listed))
	for _, tool := range listed {
		toolsData = append(toolsData, prompts.Tool{
			Server:   tool.Server,
			Name:     tool.Name,
			Access:   string(tool.Access),
			Trust:    string(tool.Trust),
			Required: requiredArgNames(tool.InputSchema),
		})
	}

	recommendedData := make([]prompts.RecommendedTool, 0, len(recommended))
	for _, tool := range recommended {
		recommendedData = append(recommendedData, prompts.RecommendedTool{
			Server:      tool.Server,
			Name:        tool.Name,
			Access:      string(tool.Access),
			Trust:       string(tool.Trust),
			Description: tool.Description,
			Note:        tool.Note,
			Schema:      compactSchema(tool.InputSchema),
		})
	}

	text, _, err = prompts.Render("agent", prompts.AgentData{
		Schema:      schemaJSONValue(schema),
		Tools:       toolsData,
		Recommended: recommendedData,
	})
	if err != nil {
		return "", "", err
	}

	version, err = prompts.Version("agent", "thread")
	if err != nil {
		return "", "", err
	}

	return text, version, nil
}

func renderRepairPrompt(errors []string, previous string) (text, version string, err error) {
	joined := ""

	for i, item := range errors {
		if i > 0 {
			joined += "\n"
		}

		joined += item
	}

	text, _, err = prompts.Render("repair", prompts.RepairData{
		Errors: joined,
		Turn:   previous,
	})
	if err != nil {
		return "", "", err
	}

	version, err = prompts.Version("repair", "thread")
	if err != nil {
		return "", "", err
	}

	return text, version, nil
}

func compactSchema(schema json.RawMessage) string {
	if len(schema) == 0 {
		return "{}"
	}

	var doc any
	if err := json.Unmarshal(schema, &doc); err != nil {
		return string(schema)
	}

	encoded, err := json.Marshal(doc)
	if err != nil {
		return string(schema)
	}

	return string(encoded)
}

func requiredArgNames(schema json.RawMessage) string {
	if len(schema) == 0 {
		return ""
	}

	var doc struct {
		Required []string `json:"required"`
	}

	if err := json.Unmarshal(schema, &doc); err != nil {
		return ""
	}

	names := make([]string, 0, len(doc.Required))
	seen := map[string]bool{}

	for _, name := range doc.Required {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}

		seen[name] = true
		names = append(names, name)
	}

	sort.Strings(names)

	return strings.Join(names, ", ")
}

func encodeRaw(raw, reasoning string) string {
	payload := map[string]string{"content": raw}
	if reasoning != "" {
		payload["reasoning"] = reasoning
	}

	b, err := json.Marshal(payload)
	if err != nil {
		return raw
	}

	return string(b)
}

func repairOnce(ctx context.Context, chat inference.Chat, messages []inference.Message, schema map[string]any, first modelCall, valErrs []string, threadID uuid.UUID) (modelCall, string, string, error) {
	repairText, _, err := renderRepairPrompt(valErrs, first.raw)
	if err != nil {
		return modelCall{}, "", "", err
	}

	repairMessages := append(append([]inference.Message{}, messages...),
		inference.Message{Role: "assistant", Text: first.raw},
		inference.Message{Role: "user", Text: repairText},
	)

	second, err := callModel(inference.WithCall(ctx, inference.PurposeAgentRepair, threadID, uuid.Nil), chat, repairMessages, schema)
	if err != nil {
		return modelCall{}, "", "", err
	}

	_, version, err := renderRepairPrompt(valErrs, second.raw)
	if err != nil {
		return modelCall{}, "", "", err
	}

	return second, promptNameRepair, version, nil
}
