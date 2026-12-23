package jobs

import "github.com/google/uuid"

// AgentArgs is the River job that runs one agent round on a capture.
type AgentArgs struct {
	CaptureID uuid.UUID `json:"capture_id"`
	Trigger   string    `json:"trigger,omitempty"`
}

// Kind implements JobArgs.
func (AgentArgs) Kind() string { return "agent" }
