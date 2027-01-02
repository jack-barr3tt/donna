package memory

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/words"
)

const (
	hintTopK      = 5
	hintTermLimit = 8
	hintMinToken  = 3
)

// Hints returns theme terms from memories that match text. It does not record a
// use. An empty query returns no terms.
func (s *Service) Hints(ctx context.Context, text string) ([]string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return []string{}, nil
	}

	hits, err := s.searchHintMemories(ctx, text)
	if err != nil {
		return nil, err
	}

	return extractThemes(hits), nil
}

func (s *Service) searchHintMemories(ctx context.Context, text string) ([]Hit, error) {
	q := Query{Text: text, Limit: hintTopK}

	if !s.useHybrid() {
		return s.fullTextSearch(ctx, q)
	}

	vec, err := s.embedQuery(ctx, text, inference.PurposeMemoryHintEmbed)
	if err != nil || len(vec) == 0 {
		return s.fullTextSearch(ctx, q)
	}

	hits, err := s.db.SearchHits(ctx, store.SearchQuery{
		Table:     memoriesTable,
		Text:      text,
		Vector:    vec,
		Model:     s.currentModel(),
		Limit:     q.Limit,
		MinCosine: searchMinCosine,
		Filter:    "deleted_at IS NULL",
	})
	if err != nil {
		return nil, fmt.Errorf("hint memories: %w", err)
	}

	return s.loadHits(ctx, hits)
}

func extractThemes(hits []Hit) []string {
	out := make([]string, 0, hintTermLimit)
	seen := map[string]bool{}

	add := func(term string) {
		if len(out) >= hintTermLimit {
			return
		}

		term = strings.ToLower(strings.TrimSpace(term))
		if !keepTheme(term) || seen[term] {
			return
		}

		seen[term] = true
		out = append(out, term)
	}

	for _, hit := range hits {
		for _, tag := range hit.Tags {
			for _, token := range themeTokens(tag) {
				add(token)
			}
		}
	}

	for _, hit := range hits {
		for _, token := range themeTokens(hit.Content) {
			add(token)
		}
	}

	return out
}

func themeTokens(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

func keepTheme(term string) bool {
	if len(term) < hintMinToken {
		return false
	}

	return !words.Stopword(term)
}
