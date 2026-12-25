package jobs

import "github.com/google/uuid"

// AgentArgs is the River job that runs one agent round on a capture.
type AgentArgs struct {
	CaptureID  uuid.UUID  `json:"capture_id"`
	Trigger    string     `json:"trigger,omitempty"`
	UndoCallID *uuid.UUID `json:"undo_call_id,omitempty"`
}

// Kind implements JobArgs.
func (AgentArgs) Kind() string { return "agent" }

// ExecuteCallArgs is the River job that runs one approved impure call.
type ExecuteCallArgs struct {
	CallID uuid.UUID `json:"call_id"`
}

// Kind implements JobArgs.
func (ExecuteCallArgs) Kind() string { return "execute_call" }

// FollowupArgs is the River job that fires one scheduled follow-up.
type FollowupArgs struct {
	FollowupID uuid.UUID `json:"followup_id"`
}

// Kind implements JobArgs.
func (FollowupArgs) Kind() string { return "followup" }
