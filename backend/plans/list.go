package plans

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// AwaitingPlan is a plan waiting for a decision, with its capture text.
type AwaitingPlan struct {
	Plan
	CaptureBody      string
	CaptureStatus    string
	CaptureCreatedAt time.Time
}

// ListAwaiting returns plans that still need a decision, oldest first.
func (s *Service) ListAwaiting(ctx context.Context) ([]AwaitingPlan, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id, p.run_id, p.capture_id, p.summary, p.status, p.created_at, p.updated_at,
		       c.body, c.status, c.created_at
		FROM plans p
		JOIN captures c ON c.id = p.capture_id
		WHERE p.status = $1 AND p.deleted_at IS NULL AND c.deleted_at IS NULL
		ORDER BY p.created_at ASC, p.id ASC
	`, planAwaiting)
	if err != nil {
		return nil, fmt.Errorf("list awaiting plans: %w", err)
	}
	defer rows.Close()

	var (
		out []AwaitingPlan
		ids []uuid.UUID
	)

	for rows.Next() {
		var item AwaitingPlan
		if err := rows.Scan(
			&item.ID, &item.RunID, &item.CaptureID, &item.Summary, &item.Status, &item.CreatedAt, &item.UpdatedAt,
			&item.CaptureBody, &item.CaptureStatus, &item.CaptureCreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan awaiting plan: %w", err)
		}

		item.Calls = []Call{}
		out = append(out, item)
		ids = append(ids, item.ID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list awaiting plans: %w", err)
	}

	if len(ids) == 0 {
		return []AwaitingPlan{}, nil
	}

	calls, err := s.callsByPlanIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for i, item := range out {
		item.Calls = calls[item.ID]
		if item.Calls == nil {
			item.Calls = []Call{}
		}

		out[i] = item
	}

	return out, nil
}
