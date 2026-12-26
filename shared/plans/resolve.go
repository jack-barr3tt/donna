package plans

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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

// StorePlanTx inserts a plan, applies approval rules and starts execution when
// every call is already decided. awaiting is true when the user still needs to decide.
func (s *Service) StorePlanTx(ctx context.Context, tx pgx.Tx, runID, captureID uuid.UUID, summary, trigger string, calls []ProposedCall) (bool, error) {
	st := s.db.Using(tx)
	planID := uuid.New()

	if err := st.InsertPlan(ctx, planID, runID, captureID, summary); err != nil {
		return false, err
	}

	start, err := st.CountToolCallsByRun(ctx, runID)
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
		if err := st.InsertToolCall(ctx, store.ToolCall{
			ID: id, RunID: runID, PlanID: &planID, CaptureID: captureID, Position: start + i,
			Server: call.Server, Tool: call.Tool, Arguments: args, Summary: call.Summary,
		}); err != nil {
			return false, err
		}

		ids = append(ids, id)
	}

	forceManual, err := s.forceManual(ctx, captureID, trigger)
	if err != nil {
		return false, err
	}

	unknown, err := st.ListUnknownCalls(ctx, captureID)
	if err != nil {
		return false, err
	}

	now := time.Now().UTC()

	for i, call := range calls {
		if s.isPure(call.Server, call.Tool) {
			if err := st.StoreCallDecision(ctx, ids[i], callApproved, decidedByRule, nil, now); err != nil {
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

		if err := st.StoreCallDecision(ctx, ids[i], callApproved, decidedByRule, nil, now); err != nil {
			return false, err
		}
	}

	proposed, _, err := st.CountPlanDecisions(ctx, planID)
	if err != nil {
		return false, err
	}

	if proposed > 0 {
		return true, nil
	}

	if err := s.startIfDecided(ctx, tx, planID, captureID); err != nil {
		return false, err
	}

	return false, nil
}

func (s *Service) forceManual(ctx context.Context, captureID uuid.UUID, trigger string) (bool, error) {
	if trigger == triggerUndo {
		return true, nil
	}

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

// ActivityCall is a settled call with its capture text.
type ActivityCall struct {
	Call
	CaptureBody   string
	CaptureStatus string
}

// ListActivity returns settled calls, newest first.
func (s *Service) ListActivity(ctx context.Context) ([]ActivityCall, error) {
	rows, err := s.db.ListActivityCalls(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]ActivityCall, 0, len(rows))
	for _, row := range rows {
		if s.isPure(row.Server, row.Tool) {
			continue
		}

		out = append(out, ActivityCall{
			Call:          row.ToolCall,
			CaptureBody:   row.CaptureBody,
			CaptureStatus: row.CaptureStatus,
		})
	}

	return out, nil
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

// UndoTx reopens a resolved capture and starts a round that reverses one done call.
func (s *Service) UndoTx(ctx context.Context, tx pgx.Tx, callID uuid.UUID) error {
	if callID == uuid.Nil {
		return fmt.Errorf("%w: id is required", ErrInvalid)
	}

	st := s.db.Using(tx)

	peek, err := getCall(ctx, st, callID)
	if err != nil {
		return err
	}

	cap, err := lockCapture(ctx, st, peek.CaptureID)
	if err != nil {
		return err
	}

	call, err := lockCall(ctx, st, callID)
	if err != nil {
		return err
	}

	if call.Status != callDone || !cap.Status.Final() {
		return ErrInvalidState
	}

	if err := s.captures.ReopenTx(ctx, tx, cap.ID); err != nil {
		return err
	}

	id := call.ID

	return s.captures.EnqueueAgentUndoTx(ctx, tx, cap.ID, triggerUndo, &id)
}
