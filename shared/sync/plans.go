package sync

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
)

type callPayload struct {
	ID     uuid.UUID `json:"id"`
	Reason string    `json:"reason"`
}

type messageCreatePayload struct {
	ThreadID    uuid.UUID           `json:"thread_id"`
	Body        string              `json:"body"`
	Attachments []attachmentPayload `json:"attachments"`
}

// RegisterPlans adds approval, dismiss and message.create ops so undecided
// calls and awaiting plans are cancelled.
func RegisterPlans(r *Registry, svc *plans.Service) {
	r.RegisterOp("call.approve", approveHandler(svc))
	r.RegisterOp("call.reject", rejectHandler(svc))
	r.RegisterOp("thread.dismiss", dismissPlanHandler(svc))
	r.RegisterOp("message.create", messageCreateHandler(svc))
}

func approveHandler(svc *plans.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p callPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).Approve(ctx, p.ID); err != nil {
			return mapPlanErr(err)
		}

		return Applied(), nil
	}
}

func rejectHandler(svc *plans.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p callPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).Reject(ctx, p.ID, p.Reason); err != nil {
			return mapPlanErr(err)
		}

		return Applied(), nil
	}
}

func messageCreateHandler(svc *plans.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p messageCreatePayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ThreadID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		atts, err := createAttachments(p.Attachments)
		if err != nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).Send(ctx, p.ThreadID, p.Body, atts); err != nil {
			return mapPlanErr(err)
		}

		return Applied(), nil
	}
}

func dismissPlanHandler(svc *plans.Service) Handler {
	return func(ctx context.Context, st *store.Store, op Op) (Result, error) {
		var p idPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.Using(st).Dismiss(ctx, p.ID); err != nil {
			return mapThreadErr(err)
		}

		return Applied(), nil
	}
}

func mapPlanErr(err error) (Result, error) {
	switch {
	case errors.Is(err, plans.ErrCallNotFound), errors.Is(err, threads.ErrNotFound):
		return Rejected(ReasonUnknownReference), nil
	case errors.Is(err, plans.ErrInvalidState), errors.Is(err, threads.ErrIllegalTransition):
		return Rejected(ReasonInvalidState), nil
	case errors.Is(err, plans.ErrInvalid):
		return Rejected(ReasonValidation), nil
	default:
		return Result{}, err
	}
}
