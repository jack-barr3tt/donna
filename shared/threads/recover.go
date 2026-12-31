package threads

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
)

// RecoverStuckAgent enqueues the agent for thinking threads that have no
// pending agent job, for example after rate-limit retries were discarded.
func (s *Service) RecoverStuckAgent(ctx context.Context) (int, error) {
	if s.jobs == nil {
		return 0, nil
	}

	ids, err := jobs.ThinkingThreadsWithoutAgentJob(ctx, s.store.Pool())
	if err != nil {
		return 0, err
	}

	if len(ids) == 0 {
		return 0, nil
	}

	n := 0

	for _, id := range ids {
		if _, err := store.InTx(ctx, s.store, func(st *store.Store) (struct{}, error) {
			return struct{}{}, s.Using(st).EnqueueAgent(ctx, id, "thread")
		}); err != nil {
			return n, fmt.Errorf("recover agent for thread %s: %w", id, err)
		}

		n++

		slog.Info("recovered stuck agent thread", "thread_id", id)
	}

	return n, nil
}
