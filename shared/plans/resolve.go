package plans

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/tools"
)

// ProposedCall is one call to store with a plan.
type ProposedCall struct {
	Server    string
	Tool      string
	Arguments json.RawMessage
	Summary   string
}

// StorePlan inserts a plan, applies approval rules and starts execution when
// every call is already decided. awaiting is true when the user still needs to decide.
func (s *Service) StorePlan(ctx context.Context, runID, captureID uuid.UUID, summary string, calls []ProposedCall) (bool, error) {
	var awaiting bool

	err := s.inTx(ctx, func(s *Service) error {
		var err error

		awaiting, err = s.storePlan(ctx, runID, captureID, summary, calls)

		return err
	})

	return awaiting, err
}

func (s *Service) storePlan(ctx context.Context, runID, captureID uuid.UUID, summary string, calls []ProposedCall) (bool, error) {
	planID := uuid.New()

	if err := s.db.InsertPlan(ctx, planID, runID, captureID, summary); err != nil {
		return false, err
	}

	start, err := s.db.CountToolCallsByRun(ctx, runID)
	if err != nil {
		return false, err
	}

	ids := make([]uuid.UUID, 0, len(calls))
	for i, call := range calls {
		args := call.Arguments
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}

		id := uuid.New()
		if err := s.db.InsertToolCall(ctx, store.ToolCall{
			ID: id, RunID: runID, PlanID: planID, CaptureID: captureID, Position: start + i,
			Server: call.Server, Tool: call.Tool, Arguments: args, Summary: call.Summary,
		}); err != nil {
			return false, err
		}

		ids = append(ids, id)
	}

	forceManual, err := s.forceManual(ctx, captureID)
	if err != nil {
		return false, err
	}

	unknown, err := s.db.ListUnknownCalls(ctx, captureID)
	if err != nil {
		return false, err
	}

	now := time.Now().UTC()

	for i, call := range calls {
		if s.isPure(call.Server, call.Tool) {
			if err := s.db.StoreCallDecision(ctx, ids[i], callApproved, decidedByRule, nil, now); err != nil {
				return false, err
			}

			continue
		}

		if forceManual || repeatsUnknown(call, unknown) {
			continue
		}

		mode, err := s.effectiveMode(ctx, call.Server, call.Tool)
		if err != nil {
			return false, err
		}

		if mode != "auto" {
			continue
		}

		if err := s.db.StoreCallDecision(ctx, ids[i], callApproved, decidedByRule, nil, now); err != nil {
			return false, err
		}
	}

	proposed, _, err := s.db.CountPlanDecisions(ctx, planID)
	if err != nil {
		return false, err
	}

	if proposed > 0 {
		return true, nil
	}

	if err := s.startIfDecided(ctx, planID, captureID); err != nil {
		return false, err
	}

	return false, nil
}

func (s *Service) forceManual(ctx context.Context, captureID uuid.UUID) (bool, error) {
	tainted, err := s.EffectiveTaint(ctx, captureID)
	if err != nil {
		return false, err
	}

	return tainted, nil
}

func (s *Service) isPure(server, tool string) bool {
	if s.catalogue == nil {
		return false
	}

	access, ok := s.catalogue.LookupTool(server, tool)

	return ok && access == tools.AccessPure
}

func (s *Service) effectiveMode(ctx context.Context, server, tool string) (string, error) {
	mode, ok, err := s.db.GetToolRule(ctx, server, tool)
	if err != nil {
		return "", err
	}

	if ok {
		return mode, nil
	}

	if s.catalogue != nil {
		if mode, found := s.catalogue.DefaultApproval(server, tool); found {
			return mode, nil
		}
	}

	stored, found, err := s.db.GetToolServerTool(ctx, server, tool)
	if err != nil {
		return "", err
	}

	if found && stored.Access == string(tools.AccessImpure) && (stored.Approval == "auto" || stored.Approval == "manual") {
		return stored.Approval, nil
	}

	return "manual", nil
}

func repeatsUnknown(call ProposedCall, previous []store.ToolCall) bool {
	for _, prev := range previous {
		if prev.Server == call.Server && prev.Tool == call.Tool && sameJSON(prev.Arguments, call.Arguments) {
			return true
		}
	}

	return false
}

func sameJSON(a, b json.RawMessage) bool {
	var left, right any
	if json.Unmarshal(a, &left) != nil || json.Unmarshal(b, &right) != nil {
		return bytes.Equal(bytes.TrimSpace(a), bytes.TrimSpace(b))
	}

	leftJSON, err1 := json.Marshal(left)

	rightJSON, err2 := json.Marshal(right)
	if err1 != nil || err2 != nil {
		return false
	}

	return bytes.Equal(leftJSON, rightJSON)
}

// CountDoneImpureCalls counts successful impure calls on a capture.
func (s *Service) CountDoneImpureCalls(ctx context.Context, captureID uuid.UUID) (int, error) {
	calls, err := s.db.ListDoneCalls(ctx, captureID)
	if err != nil {
		return 0, err
	}

	n := 0

	for _, call := range calls {
		if s.isPure(call.Server, call.Tool) {
			continue
		}

		n++
	}

	return n, nil
}
