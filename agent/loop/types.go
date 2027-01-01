package agent

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Thread is the thread and earlier rounds assembled for this job.
type Thread struct {
	ThreadID    uuid.UUID
	Source      string
	Body        string
	CapturedAt  time.Time
	CapturedTZ  string
	Metadata    map[string]any
	Trust       string
	Tainted     bool
	Status      string
	Trigger     string
	Parent      *Thread
	Rounds      []Round
	Messages    []Message
	Images      []Image
	Attachments []Attachment
	Skip        bool
}

// Attachment is one thread file the agent can pass as a handle.
type Attachment struct {
	ID          uuid.UUID
	Kind        string
	ContentType string
	Purged      bool
}

// Image is one thread image on the thread. JPEG is set when vision prepared it.
type Image struct {
	ID        uuid.UUID
	TakenAt   string
	PlaceName string
	Locality  string
	JPEG      []byte
}

// Message is one user or agent turn on the thread.
type Message struct {
	ID        uuid.UUID
	Role      string
	Body      string
	CreatedAt time.Time
	Round     int
	Trigger   string
	Outcome   string
	Summary   string
	Tainted   bool
	Calls     []Call
	Plan      *Plan
	Questions []Question
}

// Round is one earlier agent round on the thread.
type Round struct {
	ID        uuid.UUID
	MessageID uuid.UUID
	Round     int
	Trigger   string
	Outcome   string
	Summary   string
	Tainted   bool
	CreatedAt time.Time
	Calls     []Call
	Plan      *Plan
	Questions []Question
	Messages  []Message
}

// Question is one stored question on a round or thread.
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

// Plan is a stored plan on an earlier round.
type Plan struct {
	Summary string
	Status  string
}

// Call is one tool call on an earlier round.
type Call struct {
	Server       string
	Tool         string
	Arguments    json.RawMessage
	Summary      string
	Status       string
	Result       string
	Error        string
	RejectReason string
	ReplayCut    bool
	Pure         bool
}

// RoundOutcome is one finished round to store.
type RoundOutcome struct {
	Trigger          string
	Model            string
	PromptName       string
	PromptVersion    string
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

// ProposedCall is one call in a proposed plan.
type ProposedCall struct {
	Server    string
	Tool      string
	Arguments json.RawMessage
	Summary   string
}
