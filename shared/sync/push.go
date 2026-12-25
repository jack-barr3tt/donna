package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/shared/store"
)

// OpResult is one entry in a push response.
type OpResult struct {
	OpID uuid.UUID `json:"op_id"`
	Result
}

// Push applies ops in order. Each op runs in its own transaction with its
// applied_ops row. A repeated op_id returns duplicate with the stored result.
func (s *Service) Push(ctx context.Context, ops []Op) ([]OpResult, error) {
	if len(ops) > s.pushMax {
		return nil, fmt.Errorf("%w: batch exceeds %d ops", ErrBatchTooLarge, s.pushMax)
	}

	out := make([]OpResult, 0, len(ops))
	for _, op := range ops {
		res, err := s.applyOne(ctx, op)
		if err != nil {
			return nil, err
		}

		out = append(out, OpResult{OpID: op.OpID, Result: res})
	}

	return out, nil
}

// ErrBatchTooLarge is returned when a push exceeds the configured limit.
var ErrBatchTooLarge = errors.New("push batch too large")

func (s *Service) applyOne(ctx context.Context, op Op) (Result, error) {
	if op.OpID == uuid.Nil || op.ClientTime == "" {
		return Rejected(ReasonValidation), nil
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin push: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	stored, found, err := lookupOp(ctx, s.db.Using(tx), op.OpID)
	if err != nil {
		return Result{}, err
	}

	if found {
		if err := tx.Commit(ctx); err != nil {
			return Result{}, fmt.Errorf("commit duplicate: %w", err)
		}

		return Result{Status: StatusDuplicate, Original: &stored}, nil
	}

	res, err := s.runHandler(ctx, tx, op)
	if err != nil {
		return Result{}, err
	}

	raw, err := json.Marshal(res)
	if err != nil {
		return Result{}, fmt.Errorf("encode op result: %w", err)
	}

	err = s.db.Using(tx).InsertAppliedOp(ctx, op.OpID, op.Type, raw)
	if err != nil {
		_ = tx.Rollback(ctx)
		return s.duplicateAfterConflict(ctx, op.OpID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit push: %w", err)
	}

	return res, nil
}

func (s *Service) runHandler(ctx context.Context, tx pgx.Tx, op Op) (Result, error) {
	if op.Type == "" {
		return Rejected(ReasonValidation), nil
	}

	h, ok := s.registry.ops[op.Type]
	if !ok {
		return Rejected(ReasonValidation), nil
	}

	res, err := h(ctx, tx, op)
	if err != nil {
		return Result{}, err
	}

	if res.Status == "" {
		res.Status = StatusApplied
	}

	return res, nil
}

func lookupOp(ctx context.Context, st *store.Store, id uuid.UUID) (Result, bool, error) {
	raw, found, err := st.LookupAppliedOp(ctx, id)
	if err != nil || !found {
		return Result{}, found, err
	}

	var res Result
	if err := json.Unmarshal(raw, &res); err != nil {
		return Result{}, false, fmt.Errorf("decode applied op: %w", err)
	}

	return res, true, nil
}

func (s *Service) duplicateAfterConflict(ctx context.Context, id uuid.UUID, insertErr error) (Result, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin duplicate lookup: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	stored, found, err := lookupOp(ctx, s.db.Using(tx), id)
	if err != nil {
		return Result{}, err
	}

	if !found {
		return Result{}, fmt.Errorf("insert applied op: %w", insertErr)
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit duplicate lookup: %w", err)
	}

	return Result{Status: StatusDuplicate, Original: &stored}, nil
}
