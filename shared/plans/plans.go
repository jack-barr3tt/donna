// Package plans owns agent runs, plans and tool calls.
package plans

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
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

// Run is one stored agent round.
type Run = store.AgentRun

// Plan is the calls proposed by one run.
type Plan struct {
	store.Plan
	Calls []Call
}

// Call is one stored tool call.
type Call = store.ToolCall

// Round is a run with its calls, optional plan and questions, as shown on capture detail.
type Round struct {
	Run       Run
	Calls     []Call
	Plan      *Plan
	Questions []clarifications.Question
}

// Service reads and writes runs, plans and tool calls.
type Service struct {
	pool           *pgxpool.Pool
	db             *store.Store
	captures       *captures.Service
	clarifications *clarifications.Service
	jobs           *jobs.Client
	executor       tools.Executor
	catalogue      *tools.Catalogue
}

// New returns a plans service.
func New(pool *pgxpool.Pool, svc *captures.Service) *Service {
	return &Service{pool: pool, db: store.New(pool), captures: svc}
}

// SetJobs attaches the River client used to enqueue execution and the next round.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// SetExecutor attaches the tool runner used after approval.
func (s *Service) SetExecutor(executor tools.Executor) {
	s.executor = executor
}

// SetClarifications attaches the questions store used for rounds and dismiss.
func (s *Service) SetClarifications(store *clarifications.Service) {
	s.clarifications = store
}

// SetCatalogue attaches the tool catalogue used to resolve approval defaults.
func (s *Service) SetCatalogue(catalogue *tools.Catalogue) {
	s.catalogue = catalogue
}

// Using returns a service that runs on st.
func (s *Service) Using(st *store.Store) *Service {
	c := *s
	c.db = st

	if c.captures != nil {
		c.captures = c.captures.Using(st)
	}

	if c.clarifications != nil {
		c.clarifications = c.clarifications.Using(st)
	}

	return &c
}

func (s *Service) inTx(ctx context.Context, fn func(*Service) error) error {
	return s.db.InTx(ctx, func(st *store.Store) error {
		return fn(s.Using(st))
	})
}

// EffectiveTaint reports whether the capture is tainted.
func (s *Service) EffectiveTaint(ctx context.Context, captureID uuid.UUID) (bool, error) {
	cap, err := s.captures.Get(ctx, captureID)
	if err != nil {
		return false, err
	}

	return s.captureTainted(ctx, cap)
}

func (s *Service) captureTainted(ctx context.Context, cap captures.Capture) (bool, error) {
	if cap.Trust == "untrusted" {
		return true, nil
	}

	runs, err := s.db.ListAgentRuns(ctx, cap.ID)
	if err != nil {
		return false, err
	}

	for _, run := range runs {
		if run.Tainted {
			return true, nil
		}
	}

	if cap.ParentCaptureID == nil {
		return false, nil
	}

	parent, err := s.captures.Get(ctx, *cap.ParentCaptureID)
	if err != nil {
		return false, err
	}

	return s.captureTainted(ctx, parent)
}

// RoundsByCapture returns rounds for a capture, oldest first.
func (s *Service) RoundsByCapture(ctx context.Context, captureID uuid.UUID) ([]Round, error) {
	runs, err := s.runsByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	plansByRun, err := s.plansByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	questionsByRun := map[uuid.UUID][]clarifications.Question{}

	if s.clarifications != nil {
		all, err := s.clarifications.ByCapture(ctx, captureID)
		if err != nil {
			return nil, err
		}

		for _, question := range all {
			if question.RunID == nil {
				continue
			}

			questionsByRun[*question.RunID] = append(questionsByRun[*question.RunID], question)
		}
	}

	callsByRun, err := s.callsByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	out := make([]Round, 0, len(runs))
	for _, run := range runs {
		round := Round{Run: run, Calls: callsByRun[run.ID], Questions: questionsByRun[run.ID]}
		if round.Calls == nil {
			round.Calls = []Call{}
		}

		if plan, ok := plansByRun[run.ID]; ok {
			p := plan
			round.Plan = &p
		}

		if round.Questions == nil {
			round.Questions = []clarifications.Question{}
		}

		out = append(out, round)
	}

	return out, nil
}

func (s *Service) runsByCapture(ctx context.Context, captureID uuid.UUID) ([]Run, error) {
	rows, err := s.db.ListAgentRuns(ctx, captureID)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

func (s *Service) plansByCapture(ctx context.Context, captureID uuid.UUID) (map[uuid.UUID]Plan, error) {
	rows, err := s.db.ListPlansByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	out := make(map[uuid.UUID]Plan)
	for _, row := range rows {
		out[row.RunID] = fromStorePlan(row)
	}

	return out, nil
}

func (s *Service) callsByPlanIDs(ctx context.Context, planIDs []uuid.UUID) (map[uuid.UUID][]Call, error) {
	rows, err := s.db.ListToolCallsByPlanIDs(ctx, planIDs)
	if err != nil {
		return nil, err
	}

	out := make(map[uuid.UUID][]Call)

	for _, row := range rows {
		out[row.PlanID] = append(out[row.PlanID], row)
	}

	return out, nil
}

func (s *Service) callsByCapture(ctx context.Context, captureID uuid.UUID) (map[uuid.UUID][]Call, error) {
	rows, err := s.db.ListToolCallsByCapture(ctx, captureID)
	if err != nil {
		return nil, err
	}

	out := make(map[uuid.UUID][]Call)
	for _, row := range rows {
		out[row.RunID] = append(out[row.RunID], row)
	}

	return out, nil
}

func fromStorePlan(plan store.Plan) Plan {
	return Plan{Plan: plan}
}
