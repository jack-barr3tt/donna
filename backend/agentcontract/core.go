// Package agentcontract is the contract between Donna Agent and Donna Core
// (spec §3.2). Agent and Core both import it; neither imports the other.
package agentcontract

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Core is what the agent needs from Donna Core.
type Core interface {
	LoadThread(ctx context.Context, captureID uuid.UUID, trigger string) (Thread, error)
	StoreRound(ctx context.Context, captureID uuid.UUID, outcome RoundOutcome) error
}

// Thread is the capture and earlier rounds Core assembled for this job.
type Thread struct {
	CaptureID  uuid.UUID
	Source     string
	Body       string
	CapturedAt time.Time
	CapturedTZ string
	Metadata   map[string]any
	Trust      string
	Tainted    bool
	Status     string
	Trigger    string
	UndoCallID *uuid.UUID
	Parent     *Thread
	Rounds     []Round
	Skip       bool
}

// Round is one earlier agent round on the thread.
type Round struct {
	ID      uuid.UUID
	Round   int
	Trigger string
	Outcome string
	Summary string
	Tainted bool
	Steps   []PureTurn
	Plan    *Plan
}

// PureTurn is one calls turn stored on a round.
type PureTurn struct {
	Calls []PureCall `json:"calls"`
}

// PureCall is one pure tool call and its result.
type PureCall struct {
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Result    string          `json:"result,omitempty"`
	Error     string          `json:"error,omitempty"`
	Trust     string          `json:"trust,omitempty"`
}

// Plan is a stored plan on an earlier round.
type Plan struct {
	Summary string
	Status  string
	Calls   []Call
}

// Call is one impure tool call on an earlier plan.
type Call struct {
	Server       string
	Tool         string
	Arguments    json.RawMessage
	Summary      string
	Status       string
	Result       string
	Error        string
	RejectReason string
}

// RoundOutcome is one finished round handed back to Core.
type RoundOutcome struct {
	Trigger          string
	UndoCallID       *uuid.UUID
	Model            string
	PromptName       string
	PromptVersion    string
	Steps            json.RawMessage
	Tainted          bool
	RawOutput        string
	Outcome          string
	Summary          string
	ValidationErrors []string
	LatencyMS        int
	Plan             *ProposedPlan
}

// ProposedPlan is a plan the agent wants Core to store.
type ProposedPlan struct {
	Summary string
	Calls   []ProposedCall
}

// ProposedCall is one impure call in a proposed plan.
type ProposedCall struct {
	Server    string
	Tool      string
	Arguments json.RawMessage
	Summary   string
}
