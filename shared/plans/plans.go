// Package plans owns plans and tool calls.
package plans

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
	"github.com/jack-barr3tt/donna/shared/tools"
)

const (
	triggerPlanFinished = "plan_finished"

	callProposed  = "proposed"
	callApproved  = "approved"
	callRejected  = "rejected"
	callCancelled = "cancelled"
	callExecuting = "executing"
	callDone      = "done"
	callFailed    = "failed"
	callUnknown   = "unknown"

	planAwaiting  = "awaiting_approval"
	planExecuting = "executing"
	planFinished  = "finished"
	planCancelled = "cancelled"

	decidedByUser = "user"
	decidedByRule = "rule"
)

// Plan is the calls proposed on one agent message.
type Plan struct {
	store.Plan
	Calls []Call
}

// Call is one stored tool call.
type Call = store.ToolCall

// Turn is an agent message with its calls, optional plan and questions.
type Turn struct {
	Message   store.Message
	Calls     []Call
	Plan      *Plan
	Questions []questions.Question
}

// Service reads and writes plans and tool calls.
type Service struct {
	pool      *pgxpool.Pool
	db        *store.Store
	threads   *threads.Service
	questions *questions.Service
	jobs      *jobs.Client
	executor  tools.Executor
	catalogue *tools.Catalogue
}

// New returns a plans service.
func New(pool *pgxpool.Pool, svc *threads.Service) *Service {
	return &Service{pool: pool, db: store.New(pool), threads: svc}
}

// SetJobs attaches the River client used to enqueue execution and the next turn.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// SetExecutor attaches the tool runner used after approval.
func (s *Service) SetExecutor(executor tools.Executor) {
	s.executor = executor
}

// SetQuestions attaches the questions store used for turns and dismiss.
func (s *Service) SetQuestions(store *questions.Service) {
	s.questions = store
}

// SetCatalogue attaches the tool catalogue used to resolve approval defaults.
func (s *Service) SetCatalogue(catalogue *tools.Catalogue) {
	s.catalogue = catalogue
}

// Using returns a service that runs on st.
func (s *Service) Using(st *store.Store) *Service {
	c := *s
	c.db = st

	if c.threads != nil {
		c.threads = c.threads.Using(st)
	}

	if c.questions != nil {
		c.questions = c.questions.Using(st)
	}

	return &c
}

func (s *Service) inTx(ctx context.Context, fn func(*Service) error) error {
	return s.db.InTx(ctx, func(st *store.Store) error {
		return fn(s.Using(st))
	})
}

// EffectiveTaint reports whether the thread is tainted.
func (s *Service) EffectiveTaint(ctx context.Context, threadID uuid.UUID) (bool, error) {
	thread, err := s.threads.Get(ctx, threadID)
	if err != nil {
		return false, err
	}

	return s.threadTainted(ctx, thread)
}

func (s *Service) threadTainted(ctx context.Context, thread threads.Thread) (bool, error) {
	if thread.Trust == "untrusted" {
		return true, nil
	}

	messages, err := s.db.ListAgentMessages(ctx, thread.ID)
	if err != nil {
		return false, err
	}

	for _, message := range messages {
		if message.Tainted {
			return true, nil
		}
	}

	if thread.ParentThreadID == nil {
		return false, nil
	}

	parent, err := s.threads.Get(ctx, *thread.ParentThreadID)
	if err != nil {
		return false, err
	}

	return s.threadTainted(ctx, parent)
}

// TurnsByThread returns agent turns for a thread, oldest first.
func (s *Service) TurnsByThread(ctx context.Context, threadID uuid.UUID) ([]Turn, error) {
	messages, err := s.db.ListAgentMessages(ctx, threadID)
	if err != nil {
		return nil, err
	}

	plansByMessage, err := s.plansByThread(ctx, threadID)
	if err != nil {
		return nil, err
	}

	questionsByMessage := map[uuid.UUID][]questions.Question{}

	if s.questions != nil {
		all, err := s.questions.ByThread(ctx, threadID)
		if err != nil {
			return nil, err
		}

		for _, question := range all {
			questionsByMessage[question.MessageID] = append(questionsByMessage[question.MessageID], question)
		}
	}

	callsByPlan, err := s.callsByThreadPlan(ctx, threadID)
	if err != nil {
		return nil, err
	}

	out := make([]Turn, 0, len(messages))
	for _, message := range messages {
		turn := Turn{Message: message, Questions: questionsByMessage[message.ID]}
		if plan, ok := plansByMessage[message.ID]; ok {
			p := plan

			p.Calls = callsByPlan[plan.ID]
			if p.Calls == nil {
				p.Calls = []Call{}
			}

			turn.Plan = &p
			turn.Calls = p.Calls
		}

		if turn.Calls == nil {
			turn.Calls = []Call{}
		}

		if turn.Questions == nil {
			turn.Questions = []questions.Question{}
		}

		out = append(out, turn)
	}

	return out, nil
}

func (s *Service) plansByThread(ctx context.Context, threadID uuid.UUID) (map[uuid.UUID]Plan, error) {
	rows, err := s.db.ListPlansByThread(ctx, threadID)
	if err != nil {
		return nil, err
	}

	out := make(map[uuid.UUID]Plan)
	for _, row := range rows {
		out[row.MessageID] = fromStorePlan(row)
	}

	return out, nil
}

func (s *Service) callsByThreadPlan(ctx context.Context, threadID uuid.UUID) (map[uuid.UUID][]Call, error) {
	rows, err := s.db.ListToolCallsByThread(ctx, threadID)
	if err != nil {
		return nil, err
	}

	out := make(map[uuid.UUID][]Call)
	for _, row := range rows {
		out[row.PlanID] = append(out[row.PlanID], row)
	}

	return out, nil
}

func fromStorePlan(plan store.Plan) Plan {
	return Plan{Plan: plan}
}
