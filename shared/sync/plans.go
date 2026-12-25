package sync

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/plans"
)

type callPayload struct {
	ID     uuid.UUID `json:"id"`
	Reason string    `json:"reason"`
}

// RegisterPlans adds approval ops and replaces dismiss so undecided calls are cancelled.
func RegisterPlans(r *Registry, svc *plans.Service) {
	r.RegisterOp("call.approve", approveHandler(svc))
	r.RegisterOp("call.reject", rejectHandler(svc))
	r.RegisterOp("call.undo", undoHandler(svc))
	r.RegisterOp("capture.dismiss", dismissPlanHandler(svc))
}

func approveHandler(svc *plans.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p callPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.ApproveTx(ctx, tx, p.ID); err != nil {
			return mapPlanErr(err)
		}

		return Applied(), nil
	}
}

func rejectHandler(svc *plans.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p callPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.RejectTx(ctx, tx, p.ID, p.Reason); err != nil {
			return mapPlanErr(err)
		}

		return Applied(), nil
	}
}

func undoHandler(svc *plans.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p callPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.UndoTx(ctx, tx, p.ID); err != nil {
			return mapPlanErr(err)
		}

		return Applied(), nil
	}
}

func dismissPlanHandler(svc *plans.Service) Handler {
	return func(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
		var p idPayload
		if err := decodePayload(op, &p); err != nil {
			return Rejected(ReasonValidation), nil
		}

		if p.ID == uuid.Nil {
			return Rejected(ReasonValidation), nil
		}

		if err := svc.DismissTx(ctx, tx, p.ID); err != nil {
			return mapCaptureErr(err)
		}

		return Applied(), nil
	}
}

func mapPlanErr(err error) (Result, error) {
	switch {
	case errors.Is(err, plans.ErrCallNotFound), errors.Is(err, captures.ErrNotFound):
		return Rejected(ReasonUnknownReference), nil
	case errors.Is(err, plans.ErrInvalidState), errors.Is(err, captures.ErrIllegalTransition):
		return Rejected(ReasonInvalidState), nil
	case errors.Is(err, plans.ErrInvalid):
		return Rejected(ReasonValidation), nil
	default:
		return Result{}, err
	}
}
