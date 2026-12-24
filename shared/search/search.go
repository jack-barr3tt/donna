// Package search runs Postgres full-text and vector search and merges the
// two ranked lists with reciprocal rank fusion (spec §8.7).
package search

import (
	"context"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
)

const (
	// RRFK is the reciprocal-rank-fusion constant.
	RRFK = 60
	// DefaultCandidates is how many rows each half returns before fusion.
	DefaultCandidates = 50
)

// Table names the full-text and vector columns to search.
type Table struct {
	Name         string
	IDColumn     string
	TextColumn   string
	VectorColumn string
	ModelColumn  string
}

// Query is one hybrid or full-text lookup.
type Query struct {
	Table      Table
	Text       string
	Vector     []float32
	Model      string
	Limit      int
	Candidates int
	Filter     string
	FilterArgs []any
}

// Find returns the top ids. A nil or empty Vector runs full-text only.
func Find(ctx context.Context, st *store.Store, q Query) ([]uuid.UUID, error) {
	return st.SearchIDs(ctx, store.SearchQuery{
		Table: store.SearchTable{
			Name:         q.Table.Name,
			IDColumn:     q.Table.IDColumn,
			TextColumn:   q.Table.TextColumn,
			VectorColumn: q.Table.VectorColumn,
			ModelColumn:  q.Table.ModelColumn,
		},
		Text:       q.Text,
		Vector:     q.Vector,
		Model:      q.Model,
		Limit:      q.Limit,
		Candidates: q.Candidates,
		Filter:     q.Filter,
		FilterArgs: q.FilterArgs,
	})
}

// EncodeVector formats v as a pgvector literal.
func EncodeVector(v []float32) string {
	return store.EncodeVector(v)
}
