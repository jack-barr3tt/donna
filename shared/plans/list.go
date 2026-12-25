package plans

import (
	"context"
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
	rows, err := s.db.ListAwaitingPlans(ctx, planAwaiting)
	if err != nil {
		return nil, err
	}

	var (
		out []AwaitingPlan
		ids []uuid.UUID
	)

	for _, row := range rows {
		item := AwaitingPlan{
			Plan:             fromStorePlan(row.Plan),
			CaptureBody:      row.CaptureBody,
			CaptureStatus:    row.CaptureStatus,
			CaptureCreatedAt: row.CaptureCreatedAt,
		}
		item.Calls = []Call{}
		out = append(out, item)
		ids = append(ids, item.ID)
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
