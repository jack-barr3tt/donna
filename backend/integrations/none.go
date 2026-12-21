package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const coreName = "core"

// Core is the built-in lookup and action types that belong to Donna itself.
type Core struct{}

// Name implements Integration.
func (Core) Name() string { return coreName }

// Health implements Integration.
func (Core) Health(context.Context) error { return nil }

// Actions implements ActionProvider. Only none is registered here; later tickets add the rest.
func (Core) Actions() []ActionType {
	return []ActionType{noneAction()}
}

// RegisterCore adds the core types to r.
func RegisterCore(r *Registry) error {
	return r.RegisterCore(Core{})
}

type noneParams struct {
	Reason string `json:"reason"`
}

func noneAction() ActionType {
	return ActionType{
		Name:            "none",
		Description:     "Take no action. Use when the capture needs nothing done.",
		Params:          json.RawMessage(`{"type":"object","properties":{"reason":{"type":"string"}},"required":["reason"],"additionalProperties":false}`),
		Example:         json.RawMessage(`{"reason":"already on the calendar"}`),
		DefaultApproval: ApprovalAuto,
		Validate:        validateNone,
		Execute:         executeNone,
		Undo:            undoNone,
		Display:         displayNone,
	}
}

func validateNone(_ context.Context, p Params, _ ValidationContext) error {
	var got noneParams
	if err := json.Unmarshal(p, &got); err != nil {
		return fmt.Errorf("none params: %w", err)
	}
	if strings.TrimSpace(got.Reason) == "" {
		return fmt.Errorf("none.reason is required")
	}
	return nil
}

func executeNone(_ context.Context, _ Params) (ExternalRef, Undo, error) {
	return json.RawMessage(`{}`), json.RawMessage(`{}`), nil
}

func undoNone(context.Context, ExternalRef, Undo) error { return nil }

func displayNone(p Params, _ *ExternalRef) Display {
	var got noneParams
	_ = json.Unmarshal(p, &got)
	return Display{Title: "No action", Subtitle: got.Reason}
}
