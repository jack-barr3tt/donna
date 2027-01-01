package plans

import (
	"context"
)

// DecisionCount is approved and rejected counts for one tool.
type DecisionCount struct {
	Server   string
	Tool     string
	Approved int
	Rejected int
}

// DecisionCounts returns approved and rejected counts per tool.
func (s *Service) DecisionCounts(ctx context.Context) ([]DecisionCount, error) {
	rows, err := s.db.ListToolDecisionCounts(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]DecisionCount, 0, len(rows))
	for _, row := range rows {
		out = append(out, DecisionCount{
			Server:   row.Server,
			Tool:     row.Tool,
			Approved: row.Approved,
			Rejected: row.Rejected,
		})
	}

	return out, nil
}
