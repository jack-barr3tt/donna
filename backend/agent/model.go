package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jack-barr3tt/donna/backend/agent/prompts"
	"github.com/jack-barr3tt/donna/backend/inference"
)

const (
	promptNameTriage = "triage"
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

func renderTriagePrompt(schema map[string]any) (text, version string, err error) {
	schemaText, err := schemaJSON(schema)
	if err != nil {
		return "", "", err
	}
	return prompts.Render("triage", prompts.TriageData{
		Schema: schemaText,
	})
}

func renderRepairPrompt(errors []string, previous string) (text, version string, err error) {
	joined := ""
	for i, item := range errors {
		if i > 0 {
			joined += "\n"
		}
		joined += item
	}
	return prompts.Render("repair", prompts.RepairData{
		Errors: joined,
		Plan:   previous,
	})
}

func schemaJSON(schema map[string]any) (string, error) {
	b, err := json.Marshal(schema)
	if err != nil {
		return "", fmt.Errorf("encode schema: %w", err)
	}
	return string(b), nil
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

// repairOnce asks the model to correct invalid output. Ticket 020 uses this
// after turn validation fails.
func repairOnce(ctx context.Context, chat inference.Chat, messages []inference.Message, schema map[string]any, first modelCall, valErrs []string) (modelCall, string, string, error) {
	repairText, _, err := renderRepairPrompt(valErrs, first.raw)
	if err != nil {
		return modelCall{}, "", "", err
	}
	repairMessages := append(append([]inference.Message{}, messages...),
		inference.Message{Role: "assistant", Text: first.raw},
		inference.Message{Role: "user", Text: repairText},
	)
	second, err := callModel(ctx, chat, repairMessages, schema)
	if err != nil {
		return modelCall{}, "", "", err
	}
	_, version, err := renderRepairPrompt(valErrs, second.raw)
	if err != nil {
		return modelCall{}, "", "", err
	}
	return second, promptNameRepair, version, nil
}
