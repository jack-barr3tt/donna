package memory

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// fullText ranks memories with Postgres full-text search.
type fullText struct {
	db *pgxpool.Pool
}

func (f *fullText) Search(ctx context.Context, q Query) ([]Memory, error) {
	text := strings.TrimSpace(q.Text)
	if q.Limit <= 0 {
		q.Limit = 15
	}

	if text == "" {
		rows, err := f.db.Query(ctx, `
			SELECT `+memoryColumns+`
			FROM memories
			WHERE deleted_at IS NULL
			  AND ($1::boolean IS NULL OR confirmed = $1)
			ORDER BY updated_at DESC, id
			LIMIT $2
		`, q.Confirmed, q.Limit)
		if err != nil {
			return nil, fmt.Errorf("list memories for search: %w", err)
		}

		out, err := scanMemories(rows)
		if err != nil {
			return nil, fmt.Errorf("list memories for search: %w", err)
		}

		return out, nil
	}

	rows, err := f.db.Query(ctx, `
		SELECT `+memoryColumns+`
		FROM memories
		WHERE deleted_at IS NULL
		  AND ($1::boolean IS NULL OR confirmed = $1)
		  AND search @@ websearch_to_tsquery('english', $2)
		ORDER BY ts_rank(search, websearch_to_tsquery('english', $2)) DESC, updated_at DESC
		LIMIT $3
	`, q.Confirmed, text, q.Limit)
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}

	out, err := scanMemories(rows)
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}

	return out, nil
}
