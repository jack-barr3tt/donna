package plans

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
	"github.com/jack-barr3tt/donna/shared/tools"
)

var urlPattern = regexp.MustCompile(`https?://[^\s]+`)

const unknownCrash = "outcome unknown after a crash; the call may already have taken effect"

type executeStart struct {
	started bool
	call    Call
}

// ExecuteCall runs one approved call. A job that finds the call already
// executing marks it unknown and does not send the tool again.
func (s *Service) ExecuteCall(ctx context.Context, callID uuid.UUID) error {
	started, call, err := s.beginExecute(ctx, callID)
	if err != nil {
		return err
	}

	if !started {
		return nil
	}

	status, result, execErr, untrusted := s.invoke(ctx, call)

	return s.settleCall(ctx, call, status, result, execErr, untrusted)
}

func (s *Service) beginExecute(ctx context.Context, callID uuid.UUID) (bool, Call, error) {
	got, err := store.WithTx(ctx, s.db, func(st *store.Store) (executeStart, error) {
		peek, err := getCall(ctx, st, callID)
		if err != nil {
			if errors.Is(err, ErrCallNotFound) {
				return executeStart{}, nil
			}

			return executeStart{}, err
		}

		if _, err := lockThread(ctx, st, peek.ThreadID); err != nil {
			return executeStart{}, err
		}

		if _, err := lockPlan(ctx, st, peek.PlanID); err != nil {
			return executeStart{}, err
		}

		call, err := lockCall(ctx, st, callID)
		if err != nil {
			return executeStart{}, err
		}

		switch call.Status {
		case callExecuting:
			msg := unknownCrash
			if err := storeCallOutcome(ctx, st, call.ID, callUnknown, nil, &msg); err != nil {
				return executeStart{}, err
			}

			if err := s.Using(st).settlePlan(ctx, call.PlanID, call.ThreadID); err != nil {
				return executeStart{}, err
			}

			return executeStart{call: call}, nil
		case callApproved:
			now := time.Now().UTC()
			if err := st.MarkCallExecuting(ctx, call.ID, now); err != nil {
				return executeStart{}, err
			}

			call.Status = callExecuting

			return executeStart{started: true, call: call}, nil
		default:
			return executeStart{call: call}, nil
		}
	})

	return got.started, got.call, err
}

func (s *Service) invoke(ctx context.Context, call Call) (string, *string, *string, bool) {
	if s.executor == nil {
		msg := "no tool executor is configured"

		return callFailed, nil, &msg, false
	}

	trust := tools.TrustTrusted

	tainted, err := s.EffectiveTaint(ctx, call.ThreadID)
	if err != nil {
		msg := err.Error()
		return callFailed, nil, &msg, false
	}

	if tainted {
		trust = tools.TrustUntrusted
	}

	urls, err := s.userMessageURLs(ctx, call.ThreadID)
	if err != nil {
		msg := err.Error()
		return callFailed, nil, &msg, false
	}

	res, err := s.executor.Call(ctx, tools.Call{
		Server:    call.Server,
		Tool:      call.Tool,
		Arguments: call.Arguments,
		Context: tools.CallContext{
			ThreadID: call.ThreadID.String(),
			CallID:   call.ID.String(),
			Approved: call.DecidedBy == nil || *call.DecidedBy != decidedByRule,
			Trust:    trust,
			URLs:     urls,
		},
	})

	untrusted := res.Trust == tools.TrustUntrusted

	if err != nil {
		var callErr *tools.CallError
		if errors.As(err, &callErr) {
			msg := callErr.Error()
			if callErr.Kind == tools.FailureUnknown {
				return callUnknown, nil, &msg, untrusted
			}

			return callFailed, nil, &msg, untrusted
		}

		msg := err.Error()

		return callFailed, nil, &msg, untrusted
	}

	text := res.Text
	if res.IsError {
		return callFailed, nil, &text, untrusted
	}

	return callDone, &text, nil, untrusted
}

func (s *Service) settleCall(ctx context.Context, call Call, status string, result, execErr *string, untrusted bool) error {
	return s.db.WithTx(ctx, func(st *store.Store) error {
		if _, err := lockThread(ctx, st, call.ThreadID); err != nil {
			return err
		}

		if _, err := lockPlan(ctx, st, call.PlanID); err != nil {
			return err
		}

		current, err := lockCall(ctx, st, call.ID)
		if err != nil {
			return err
		}

		if current.Status != callExecuting {
			return nil
		}

		if err := storeCallOutcome(ctx, st, current.ID, status, result, execErr); err != nil {
			return err
		}

		if untrusted {
			plan, err := lockPlan(ctx, st, current.PlanID)
			if err != nil {
				return err
			}

			if err := st.MarkMessageTainted(ctx, plan.MessageID); err != nil {
				return err
			}
		}

		return s.Using(st).settlePlan(ctx, current.PlanID, current.ThreadID)
	})
}

func (s *Service) settlePlan(ctx context.Context, planID, threadID uuid.UUID) error {
	pending, err := s.db.CountUnsettledCalls(ctx, planID)
	if err != nil {
		return err
	}

	if pending > 0 {
		return nil
	}

	return s.finishPlan(ctx, planID, threadID, planExecuting)
}

func (s *Service) finishPlan(ctx context.Context, planID, threadID uuid.UUID, from string) error {
	n, err := s.db.FinishPlan(ctx, planID, from)
	if err != nil {
		return err
	}

	if n == 0 {
		return nil
	}

	if err := s.threads.Transition(ctx, threadID, threads.StatusQueued, nil); err != nil {
		return err
	}

	return s.threads.EnqueueAgent(ctx, threadID, triggerPlanFinished)
}

func storeCallOutcome(ctx context.Context, st *store.Store, id uuid.UUID, status string, result, execErr *string) error {
	return st.StoreCallOutcome(ctx, id, status, result, execErr)
}

func (s *Service) userMessageURLs(ctx context.Context, threadID uuid.UUID) ([]string, error) {
	messages, err := s.db.ListMessagesByThreadIDs(ctx, []uuid.UUID{threadID})
	if err != nil {
		return nil, err
	}

	var urls []string

	for _, message := range messages {
		if message.Role != store.MessageRoleUser {
			continue
		}

		urls = append(urls, urlPattern.FindAllString(message.Body, -1)...)
	}

	return urls, nil
}
