// Package search runs Postgres full-text and vector search and merges the
// two ranked lists with reciprocal rank fusion (spec §8.7).
package search

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// RRFK is the reciprocal-rank-fusion constant.
	RRFK = 60
	// DefaultCandidates is how many rows each half returns before fusion.
	DefaultCandidates = 50
)

var ident = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Querier is the database handle search uses.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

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
func Find(ctx context.Context, db Querier, q Query) ([]uuid.UUID, error) {
	if err := q.Table.validate(); err != nil {
		return nil, err
	}

	text := strings.TrimSpace(q.Text)
	if text == "" {
		return []uuid.UUID{}, nil
	}

	if q.Limit <= 0 {
		q.Limit = 15
	}

	if q.Candidates <= 0 {
		q.Candidates = DefaultCandidates
	}

	if q.Candidates < q.Limit {
		q.Candidates = q.Limit
	}

	filter, args := q.filterSQL()
	args = append(args, text)
	textArg := len(args)

	if len(q.Vector) == 0 {
		return fullText(ctx, db, q.Table, filter, args, textArg, q.Limit)
	}

	args = append(args, encodeVector(q.Vector))
	vectorArg := len(args)
	args = append(args, q.Model)
	modelArg := len(args)
	args = append(args, q.Candidates, q.Limit)
	candArg := len(args) - 1
	limitArg := len(args)

	sql := fmt.Sprintf(`
		WITH fts AS (
			SELECT %[1]s AS id,
			       ROW_NUMBER() OVER (
			           ORDER BY ts_rank(%[2]s, websearch_to_tsquery('english', $%[5]d)) DESC, %[1]s
			       ) AS rank
			FROM %[3]s
			WHERE %[4]s
			  AND %[2]s @@ websearch_to_tsquery('english', $%[5]d)
			LIMIT $%[8]d
		),
		vec AS (
			SELECT %[1]s AS id,
			       ROW_NUMBER() OVER (
			           ORDER BY %[6]s <=> $%[7]d::vector, %[1]s
			       ) AS rank
			FROM %[3]s
			WHERE %[4]s
			  AND %[6]s IS NOT NULL
			  AND ($%[9]d = '' OR %[10]s = $%[9]d)
			ORDER BY %[6]s <=> $%[7]d::vector, %[1]s
			LIMIT $%[8]d
		),
		fused AS (
			SELECT id, SUM(score) AS score
			FROM (
				SELECT id, 1.0 / (%[11]d + rank) AS score FROM fts
				UNION ALL
				SELECT id, 1.0 / (%[11]d + rank) AS score FROM vec
			) ranked
			GROUP BY id
		)
		SELECT id FROM fused
		ORDER BY score DESC, id
		LIMIT $%[12]d
	`,
		q.Table.IDColumn,
		q.Table.TextColumn,
		q.Table.Name,
		filter,
		textArg,
		q.Table.VectorColumn,
		vectorArg,
		candArg,
		modelArg,
		q.Table.ModelColumn,
		RRFK,
		limitArg,
	)

	return scanIDs(ctx, db, sql, args)
}

func fullText(ctx context.Context, db Querier, table Table, filter string, args []any, textArg, limit int) ([]uuid.UUID, error) {
	args = append(args, limit)
	limitArg := len(args)

	sql := fmt.Sprintf(`
		SELECT %s
		FROM %s
		WHERE %s
		  AND %s @@ websearch_to_tsquery('english', $%d)
		ORDER BY ts_rank(%s, websearch_to_tsquery('english', $%d)) DESC, %s
		LIMIT $%d
	`, table.IDColumn, table.Name, filter, table.TextColumn, textArg, table.TextColumn, textArg, table.IDColumn, limitArg)

	return scanIDs(ctx, db, sql, args)
}

func (q Query) filterSQL() (string, []any) {
	filter := "TRUE"
	if strings.TrimSpace(q.Filter) != "" {
		filter = q.Filter
	}

	args := append([]any(nil), q.FilterArgs...)

	return filter, args
}

func (t Table) validate() error {
	fields := []struct {
		name, value string
		required    bool
	}{
		{"table", t.Name, true},
		{"id column", t.IDColumn, true},
		{"text column", t.TextColumn, true},
		{"vector column", t.VectorColumn, true},
		{"model column", t.ModelColumn, true},
	}
	for _, field := range fields {
		if field.value == "" && !field.required {
			continue
		}

		if !ident.MatchString(field.value) {
			return fmt.Errorf("search: invalid %s %q", field.name, field.value)
		}
	}

	return nil
}

func scanIDs(ctx context.Context, db Querier, sql string, args []any) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()

	var out []uuid.UUID

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("search: %w", err)
		}

		out = append(out, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	if out == nil {
		out = []uuid.UUID{}
	}

	return out, nil
}

// EncodeVector formats v as a pgvector literal.
func EncodeVector(v []float32) string {
	return encodeVector(v)
}

func encodeVector(v []float32) string {
	if len(v) == 0 {
		return "[]"
	}

	var b strings.Builder
	b.Grow(len(v) * 8)
	b.WriteByte('[')

	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}

		b.WriteString(strconv.FormatFloat(float64(x), 'f', -1, 32))
	}

	b.WriteByte(']')

	return b.String()
}
