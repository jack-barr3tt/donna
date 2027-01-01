package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// InferenceCall is one recorded chat or embedding request.
type InferenceCall struct {
	ID               uuid.UUID
	CreatedAt        time.Time
	Kind             string
	Purpose          string
	Model            string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	CachedTokens     int
	ReasoningTokens  int
	ThreadID         *uuid.UUID
	MemoryID         *uuid.UUID
	LatencyMS        int
	OK               bool
	Error            string
}

// InferenceCallInsert is a new inference_calls row.
type InferenceCallInsert struct {
	Kind             string
	Purpose          string
	Model            string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	CachedTokens     int
	ReasoningTokens  int
	ThreadID         *uuid.UUID
	MemoryID         *uuid.UUID
	LatencyMS        int
	OK               bool
	Error            string
}

// InferenceUsageTotals is token spend over a time range.
type InferenceUsageTotals struct {
	Calls            int
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	CachedTokens     int
	ReasoningTokens  int
}

// InferenceUsageGroup is totals for one purpose or model.
type InferenceUsageGroup struct {
	Name             string
	Calls            int
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// InferenceUsageBucket is token spend for one purpose in one time bucket.
type InferenceUsageBucket struct {
	Start       time.Time
	Purpose     string
	TotalTokens int
}

// InsertInferenceCall stores one chat or embedding call.
func (s *Store) InsertInferenceCall(ctx context.Context, in InferenceCallInsert) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO inference_calls (
			id, kind, purpose, model, prompt_tokens, completion_tokens, total_tokens,
			cached_tokens, reasoning_tokens, thread_id, memory_id, latency_ms, ok, error
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`, uuid.New(), in.Kind, in.Purpose, in.Model, in.PromptTokens, in.CompletionTokens, in.TotalTokens,
		in.CachedTokens, in.ReasoningTokens, in.ThreadID, in.MemoryID, in.LatencyMS, in.OK, in.Error)
	if err != nil {
		return fmt.Errorf("insert inference call: %w", err)
	}

	return nil
}

// InferenceUsageTotals returns call and token totals in [from, to).
func (s *Store) InferenceUsageTotals(ctx context.Context, from, to time.Time) (InferenceUsageTotals, error) {
	var got InferenceUsageTotals

	err := s.db.QueryRow(ctx, `
		SELECT count(*)::int,
		       coalesce(sum(prompt_tokens), 0)::int,
		       coalesce(sum(completion_tokens), 0)::int,
		       coalesce(sum(total_tokens), 0)::int,
		       coalesce(sum(cached_tokens), 0)::int,
		       coalesce(sum(reasoning_tokens), 0)::int
		FROM inference_calls
		WHERE created_at >= $1 AND created_at < $2
	`, from, to).Scan(&got.Calls, &got.PromptTokens, &got.CompletionTokens, &got.TotalTokens, &got.CachedTokens, &got.ReasoningTokens)
	if err != nil {
		return InferenceUsageTotals{}, fmt.Errorf("inference usage totals: %w", err)
	}

	return got, nil
}

// InferenceUsageByPurpose returns totals grouped by purpose in [from, to).
func (s *Store) InferenceUsageByPurpose(ctx context.Context, from, to time.Time) ([]InferenceUsageGroup, error) {
	return s.inferenceUsageGroups(ctx, `
		SELECT purpose, count(*)::int,
		       coalesce(sum(prompt_tokens), 0)::int,
		       coalesce(sum(completion_tokens), 0)::int,
		       coalesce(sum(total_tokens), 0)::int
		FROM inference_calls
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY purpose
		ORDER BY sum(total_tokens) DESC, purpose
	`, from, to)
}

// InferenceUsageByModel returns totals grouped by model in [from, to).
func (s *Store) InferenceUsageByModel(ctx context.Context, from, to time.Time) ([]InferenceUsageGroup, error) {
	return s.inferenceUsageGroups(ctx, `
		SELECT model, count(*)::int,
		       coalesce(sum(prompt_tokens), 0)::int,
		       coalesce(sum(completion_tokens), 0)::int,
		       coalesce(sum(total_tokens), 0)::int
		FROM inference_calls
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY model
		ORDER BY sum(total_tokens) DESC, model
	`, from, to)
}

func (s *Store) inferenceUsageGroups(ctx context.Context, query string, from, to time.Time) ([]InferenceUsageGroup, error) {
	rows, err := s.db.Query(ctx, query, from, to)
	if err != nil {
		return nil, fmt.Errorf("inference usage groups: %w", err)
	}
	defer rows.Close()

	var out []InferenceUsageGroup

	for rows.Next() {
		var got InferenceUsageGroup
		if err := rows.Scan(&got.Name, &got.Calls, &got.PromptTokens, &got.CompletionTokens, &got.TotalTokens); err != nil {
			return nil, fmt.Errorf("scan inference usage group: %w", err)
		}

		out = append(out, got)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inference usage groups: %w", err)
	}

	if out == nil {
		out = []InferenceUsageGroup{}
	}

	return out, nil
}

// InferenceUsageSeries returns total tokens per UTC bucket and purpose in [from, to).
func (s *Store) InferenceUsageSeries(ctx context.Context, from, to time.Time, bucket string) ([]InferenceUsageBucket, error) {
	if bucket != "hour" && bucket != "day" {
		return nil, fmt.Errorf("inference usage bucket must be hour or day")
	}

	rows, err := s.db.Query(ctx, `
		SELECT date_trunc($3, created_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC',
		       purpose,
		       coalesce(sum(total_tokens), 0)::int
		FROM inference_calls
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY 1, 2
		ORDER BY 1, 2
	`, from, to, bucket)
	if err != nil {
		return nil, fmt.Errorf("inference usage series: %w", err)
	}
	defer rows.Close()

	var out []InferenceUsageBucket

	for rows.Next() {
		var got InferenceUsageBucket
		if err := rows.Scan(&got.Start, &got.Purpose, &got.TotalTokens); err != nil {
			return nil, fmt.Errorf("scan inference usage bucket: %w", err)
		}

		got.Start = got.Start.UTC()
		out = append(out, got)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inference usage series: %w", err)
	}

	if out == nil {
		out = []InferenceUsageBucket{}
	}

	return out, nil
}

// InferenceCallAfter is the keyset position after the last call of a page.
type InferenceCallAfter struct {
	CreatedAt time.Time `json:"created_at"`
	ID        uuid.UUID `json:"id"`
}

// ListRecentInferenceCalls returns the newest calls in [from, to).
// A limit of 0 or less returns every matching call. after continues from that call.
func (s *Store) ListRecentInferenceCalls(ctx context.Context, from, to time.Time, limit int, after *InferenceCallAfter) ([]InferenceCall, error) {
	query := `
		SELECT id, created_at, kind, purpose, model, prompt_tokens, completion_tokens, total_tokens,
		       cached_tokens, reasoning_tokens, thread_id, memory_id, latency_ms, ok, error
		FROM inference_calls
		WHERE created_at >= $1 AND created_at < $2
	`
	args := []any{from, to}

	if after != nil {
		query += ` AND (created_at, id) < ($3, $4)`

		args = append(args, after.CreatedAt, after.ID)
	}

	query += ` ORDER BY created_at DESC, id DESC`

	if limit > 0 {
		query += fmt.Sprintf(` LIMIT $%d`, len(args)+1)

		args = append(args, limit)
	}

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list inference calls: %w", err)
	}
	defer rows.Close()

	var out []InferenceCall

	for rows.Next() {
		var got InferenceCall
		if err := rows.Scan(
			&got.ID, &got.CreatedAt, &got.Kind, &got.Purpose, &got.Model,
			&got.PromptTokens, &got.CompletionTokens, &got.TotalTokens,
			&got.CachedTokens, &got.ReasoningTokens, &got.ThreadID, &got.MemoryID,
			&got.LatencyMS, &got.OK, &got.Error,
		); err != nil {
			return nil, fmt.Errorf("scan inference call: %w", err)
		}

		got.CreatedAt = got.CreatedAt.UTC()
		out = append(out, got)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list inference calls: %w", err)
	}

	if out == nil {
		out = []InferenceCall{}
	}

	return out, nil
}
