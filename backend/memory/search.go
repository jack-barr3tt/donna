package memory

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/search"
)

var memoriesTable = search.Table{
	Name:         "memories",
	IDColumn:     "id",
	TextColumn:   "search",
	VectorColumn: "embedding",
	ModelColumn:  "embedding_model",
}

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

	ids, err := search.Find(ctx, f.db, search.Query{
		Table:      memoriesTable,
		Text:       text,
		Limit:      q.Limit,
		Filter:     "deleted_at IS NULL AND ($1::boolean IS NULL OR confirmed = $1)",
		FilterArgs: []any{q.Confirmed},
	})
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}

	return loadByIDs(ctx, f.db, ids)
}

func (s *Service) searchMemories(ctx context.Context, q Query) ([]Memory, error) {
	text := strings.TrimSpace(q.Text)
	if text == "" || !s.useHybrid() {
		return (&fullText{db: s.pool}).Search(ctx, q)
	}

	vec, err := s.embedQuery(ctx, text)
	if err != nil || len(vec) == 0 {
		return (&fullText{db: s.pool}).Search(ctx, q)
	}

	if q.Limit <= 0 {
		q.Limit = s.topK
	}

	ids, err := search.Find(ctx, s.pool, search.Query{
		Table:      memoriesTable,
		Text:       text,
		Vector:     vec,
		Model:      s.currentModel(),
		Limit:      q.Limit,
		Filter:     "deleted_at IS NULL AND ($1::boolean IS NULL OR confirmed = $1)",
		FilterArgs: []any{q.Confirmed},
	})
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}

	return loadByIDs(ctx, s.pool, ids)
}

func (s *Service) embedQuery(ctx context.Context, text string) ([]float32, error) {
	embedder := s.currentEmbedder()
	if embedder == nil {
		return nil, nil
	}

	vecs, err := embedder.Embed(ctx, []string{text}, inference.KindQuery)
	if err != nil {
		return nil, err
	}

	if len(vecs) != 1 {
		return nil, fmt.Errorf("embed query: got %d vectors", len(vecs))
	}

	return vecs[0], nil
}

func loadByIDs(ctx context.Context, db querier, ids []uuid.UUID) ([]Memory, error) {
	if len(ids) == 0 {
		return []Memory{}, nil
	}

	rows, err := db.Query(ctx, `
		SELECT `+memoryColumns+`
		FROM memories
		WHERE id = ANY($1) AND deleted_at IS NULL
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("load memories: %w", err)
	}

	found, err := scanMemories(rows)
	if err != nil {
		return nil, fmt.Errorf("load memories: %w", err)
	}

	byID := make(map[uuid.UUID]Memory, len(found))
	for _, m := range found {
		byID[m.ID] = m
	}

	out := make([]Memory, 0, len(ids))
	for _, id := range ids {
		if m, ok := byID[id]; ok {
			out = append(out, m)
		}
	}

	return out, nil
}
