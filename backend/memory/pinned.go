package memory

import (
	"context"
	"fmt"
)

// PinnedUsage is the token count of every pinned memory and the configured budget.
type PinnedUsage struct {
	Tokens int
	Budget int
}

// Pinned returns pinned memories that fit in the token budget, oldest first.
func (s *Service) Pinned(ctx context.Context) ([]Memory, error) {
	all, err := s.listPinned(ctx)
	if err != nil {
		return nil, err
	}

	var (
		out   []Memory
		used  int
		first = true
	)

	for _, m := range all {
		cost := tokenCount(memoryText(m))
		if !first && used+cost > s.budget {
			break
		}

		if first && cost > s.budget {
			m.Content = cutRunes(m.Content, s.budget*4)
			out = append(out, m)

			break
		}

		out = append(out, m)
		used += cost
		first = false
	}

	if out == nil {
		out = []Memory{}
	}

	return out, nil
}

// Usage reports pinned tokens against the budget. The Memory screen warns when
// Tokens exceeds Budget.
func (s *Service) Usage(ctx context.Context) (PinnedUsage, error) {
	all, err := s.listPinned(ctx)
	if err != nil {
		return PinnedUsage{}, err
	}

	tokens := 0
	for _, m := range all {
		tokens += tokenCount(memoryText(m))
	}

	return PinnedUsage{Tokens: tokens, Budget: s.budget}, nil
}

func (s *Service) listPinned(ctx context.Context) ([]Memory, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+memoryColumns+`
		FROM memories
		WHERE deleted_at IS NULL AND pinned
		ORDER BY created_at, id
	`)
	if err != nil {
		return nil, fmt.Errorf("list pinned memories: %w", err)
	}

	out, err := scanMemories(rows)
	if err != nil {
		return nil, fmt.Errorf("list pinned memories: %w", err)
	}

	return out, nil
}

func cutRunes(s string, keep int) string {
	runes := []rune(s)
	if keep >= len(runes) {
		return s
	}

	if keep < 0 {
		keep = 0
	}

	return string(runes[:keep])
}
