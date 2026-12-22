package triage

import "encoding/json"

// Plan is the model's validated JSON plan (spec §8.3).
type Plan struct {
	Summary        string          `json:"summary"`
	Interpretation string          `json:"interpretation"`
	Confidence     float64         `json:"confidence"`
	Actions        []PlanAction    `json:"actions"`
	Clarifications []Clarification `json:"clarifications"`
}

// PlanAction is one step in a plan.
type PlanAction struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Confidence float64         `json:"confidence"`
	Rationale  string          `json:"rationale"`
	Params     json.RawMessage `json:"params"`
}

// Clarification is one question in a plan. Ticket 025 stores and handles these.
type Clarification struct {
	ID      string                `json:"id"`
	Prompt  string                `json:"prompt"`
	Kind    string                `json:"kind"`
	Options []ClarificationOption `json:"options,omitempty"`
}

// ClarificationOption is one choice on a clarification.
type ClarificationOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	URL   string `json:"url,omitempty"`
}

// ContextSnapshot is what the model saw, stored on the triage run.
type ContextSnapshot struct {
	Capture CaptureContext `json:"capture"`
	Blocks  []Block        `json:"blocks"`
}

// CaptureContext is the capture body and metadata included in a run.
type CaptureContext struct {
	ID         string         `json:"id"`
	Source     string         `json:"source"`
	Body       string         `json:"body"`
	CapturedAt string         `json:"captured_at"`
	CapturedTZ string         `json:"captured_tz"`
	Metadata   map[string]any `json:"metadata"`
	Trust      string         `json:"trust"`
}

// Block is one labelled context block in the prompt and snapshot.
type Block struct {
	Name  string `json:"name"`
	Text  string `json:"text"`
	Trust string `json:"trust"`
}
