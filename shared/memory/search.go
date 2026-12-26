package memory

import (
	"context"
	"fmt"
	"strings"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/store"
)

const closeMatchMinCosine = 0.85

var memoriesTable = store.SearchTable{
	Name:         "memories",
	IDColumn:     "id",
	TextColumn:   "search",
	VectorColumn: "embedding",
	ModelColumn:  "embedding_model",
}

func (s *Service) searchMemories(ctx context.Context, q Query) ([]Memory, error) {
	text := strings.TrimSpace(q.Text)
	if q.Limit <= 0 {
		q.Limit = 15
	}

	if text == "" || !s.useHybrid() {
		return s.fullTextSearch(ctx, q)
	}

	vec, err := s.embedQuery(ctx, text)
	if err != nil || len(vec) == 0 {
		return s.fullTextSearch(ctx, q)
	}

	if q.Limit <= 0 {
		q.Limit = s.topK
	}

	ids, err := s.db.SearchIDs(ctx, store.SearchQuery{
		Table:  memoriesTable,
		Text:   text,
		Vector: vec,
		Model:  s.currentModel(),
		Limit:  q.Limit,
		Filter: "deleted_at IS NULL",
	})
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}

	rows, err := s.db.LoadMemoriesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	return fromStoreList(rows), nil
}

func (s *Service) fullTextSearch(ctx context.Context, q Query) ([]Memory, error) {
	text := strings.TrimSpace(q.Text)
	if q.Limit <= 0 {
		q.Limit = 15
	}

	if text == "" {
		rows, err := s.db.ListMemoriesLimited(ctx, q.Limit)
		if err != nil {
			return nil, err
		}

		return fromStoreList(rows), nil
	}

	ids, err := s.db.SearchIDs(ctx, store.SearchQuery{
		Table:  memoriesTable,
		Text:   text,
		Limit:  q.Limit,
		Filter: "deleted_at IS NULL",
	})
	if err != nil {
		return nil, fmt.Errorf("search memories: %w", err)
	}

	rows, err := s.db.LoadMemoriesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	return fromStoreList(rows), nil
}

// CloseMatches returns live memories close to content, without recording a use.
func (s *Service) CloseMatches(ctx context.Context, content string, tags []string) ([]Memory, error) {
	content = strings.TrimSpace(content)
	tags = cleanTags(tags)

	if content == "" {
		return nil, wrapInvalid("content is required")
	}

	text := documentText(content, tags)

	var vec []float32

	if s.useHybrid() {
		embedded, err := s.embedQuery(ctx, text)
		if err == nil {
			vec = embedded
		}
	}

	ids, err := s.db.ListCloseMemoryIDs(ctx, store.CloseMemoryQuery{
		Content:   content,
		Text:      text,
		Vector:    vec,
		Model:     s.currentModel(),
		MinCosine: closeMatchMinCosine,
		Limit:     s.topK,
	})
	if err != nil {
		return nil, err
	}

	rows, err := s.db.LoadMemoriesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	found := fromStoreList(rows)

	ptrs := make([]*Memory, len(found))
	for i := range found {
		ptrs[i] = &found[i]
	}

	if err := s.attachLinks(ctx, s.db, ptrs); err != nil {
		return nil, err
	}

	return found, nil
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
