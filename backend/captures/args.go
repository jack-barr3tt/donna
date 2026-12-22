package captures

import "github.com/google/uuid"

// TriageArgs is the River job that triages one capture.
type TriageArgs struct {
	CaptureID uuid.UUID `json:"capture_id"`
}

// Kind implements jobs.JobArgs.
func (TriageArgs) Kind() string { return "triage" }
