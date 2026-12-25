package agent

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Thread is the capture and earlier rounds assembled for this job.
type Thread struct {
	CaptureID   uuid.UUID
	Source      string
	Body        string
	CapturedAt  time.Time
	CapturedTZ  string
	Metadata    map[string]any
	Trust       string
	Tainted     bool
	Status      string
	Trigger     string
	UndoCallID  *uuid.UUID
	UndoCall    *Call
	Parent      *Thread
	Rounds      []Round
	Notes       []Question
	Pinned      []PinnedMemory
	Images      []Image
	Attachments []Attachment
	Skip        bool
}

// Attachment is one capture file the agent can pass as a handle.
type Attachment struct {
	ID          uuid.UUID
	Kind        string
	ContentType string
	Purged      bool
}

// Image is one capture image on the thread. JPEG is set when vision prepared it.
type Image struct {
	ID        uuid.UUID
	TakenAt   string
	PlaceName string
	Locality  string
	JPEG      []byte
}

// PinnedMemory is one pinned memory added to the thread.
type PinnedMemory struct {
	ID        uuid.UUID
	Subject   string
	Content   string
	Tags      []string
	Confirmed bool
}

// Round is one earlier agent round on the thread.
type Round struct {
	ID        uuid.UUID
	Round     int
	Trigger   string
	Outcome   string
	Summary   string
	Tainted   bool
	Steps     []PureTurn
	Plan      *Plan
	Questions []Question
}

// Question is one stored clarification on a round or capture.
type Question struct {
	ID      uuid.UUID
	Prompt  string
	Kind    string
	Options []QuestionOption
	Status  string
	Answer  *QuestionAnswer
}

// QuestionOption is one choice on a question.
type QuestionOption struct {
	ID    string
	Label string
	URL   string
}

// QuestionAnswer is the winning answer to a question.
type QuestionAnswer struct {
	OptionIDs []string
	Value     string
	Text      string
	Skipped   bool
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

// RoundOutcome is one finished round to store.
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
	Questions        []ProposedQuestion
}

// ProposedQuestion is one question to store with the round.
type ProposedQuestion struct {
	ID      string
	Prompt  string
	Kind    string
	Options []QuestionOption
}

// ProposedPlan is a plan to store with the round.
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
