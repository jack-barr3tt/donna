package jobs

import "github.com/google/uuid"

// AgentArgs is the River job that runs one agent round on a thread.
type AgentArgs struct {
	ThreadID uuid.UUID `json:"thread_id"`
	Trigger  string    `json:"trigger,omitempty"`
}

// Kind implements JobArgs.
func (AgentArgs) Kind() string { return "agent" }

// ExecuteCallArgs is the River job that runs one approved call.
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

// SummarizeThreadArgs is the River job that writes a thread sidebar summary.
type SummarizeThreadArgs struct {
	ThreadID uuid.UUID `json:"thread_id"`
	Stage    string    `json:"stage"`
}

// Kind implements JobArgs.
func (SummarizeThreadArgs) Kind() string { return "summarize_thread" }

// SummarizeBackfillArgs enqueues initial summaries for threads that have none.
type SummarizeBackfillArgs struct{}

// Kind implements JobArgs.
func (SummarizeBackfillArgs) Kind() string { return "summarize_backfill" }
