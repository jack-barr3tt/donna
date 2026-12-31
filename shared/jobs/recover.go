package jobs

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const thinkingThreadsNeedingAgentSQL = `
SELECT t.id
FROM threads t
WHERE t.status = 'thinking'
  AND NOT EXISTS (
    SELECT 1
    FROM river.river_job j
    WHERE j.kind = 'agent'
      AND j.args->>'thread_id' = t.id::text
      AND j.state IN ('available', 'running', 'retryable', 'scheduled', 'pending')
  )`

// ThinkingThreadsWithoutAgentJob returns thinking threads that have no agent
// job waiting to run.
func ThinkingThreadsWithoutAgentJob(ctx context.Context, pool *pgxpool.Pool) ([]uuid.UUID, error) {
	rows, err := pool.Query(ctx, thinkingThreadsNeedingAgentSQL)
	if err != nil {
		return nil, fmt.Errorf("list thinking threads needing agent: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan thread id: %w", err)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list thinking threads needing agent: %w", err)
	}

	return ids, nil
}
