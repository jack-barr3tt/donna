package memory

import (
	"context"

	"github.com/jack-barr3tt/donna/shared/inference"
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
		cost := inference.TokenCount(memoryText(m))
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
		tokens += inference.TokenCount(memoryText(m))
	}

	return PinnedUsage{Tokens: tokens, Budget: s.budget}, nil
}

func (s *Service) listPinned(ctx context.Context) ([]Memory, error) {
	rows, err := s.db.ListPinnedMemories(ctx)
	if err != nil {
		return nil, err
	}

	return fromStoreList(rows), nil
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
