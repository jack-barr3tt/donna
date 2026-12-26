package sync

import (
	"context"
	"fmt"
	"sort"
)

// PullPage is a cursor page of typed records.
type PullPage struct {
	Records []any
	Next    int64
	HasMore bool
}

// Pull returns records with seq > since, merged across registered tables.
// The snapshot xmin filter withholds rows written by transactions that are
// not older than the oldest in-flight transaction, so a later-committed
// higher seq cannot advance the cursor past an uncommitted lower seq.
func (s *Service) Pull(ctx context.Context, since int64, limit int) (PullPage, error) {
	if since < 0 {
		since = 0
	}

	if limit <= 0 || limit > s.pullMax {
		limit = s.pullMax
	}

	tx, err := s.db.BeginRepeatableRead(ctx)
	if err != nil {
		return PullPage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st := s.db.Using(tx)
	fetch := limit + 1

	var merged []Record

	for _, pull := range s.registry.pulls {
		rows, err := pull(ctx, st, since, fetch)
		if err != nil {
			return PullPage{}, err
		}

		merged = append(merged, rows...)
	}

	sort.Slice(merged, func(i, j int) bool { return merged[i].Seq < merged[j].Seq })

	hasMore := len(merged) > limit
	if hasMore {
		merged = merged[:limit]
	}

	next := since

	records := make([]any, 0, len(merged))
	for _, rec := range merged {
		records = append(records, rec.Body)
		if rec.Seq > next {
			next = rec.Seq
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return PullPage{}, fmt.Errorf("commit pull: %w", err)
	}

	return PullPage{Records: records, Next: next, HasMore: hasMore}, nil
}
