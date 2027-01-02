package store

import (
	"context"
	"fmt"
	"time"
)

const executedToolCalls = `
	executed_at IS NOT NULL
	AND deleted_at IS NULL
	AND executed_at >= $1 AND executed_at < $2
`

// ToolUsageTotals is executed tool-call counts over a time range.
type ToolUsageTotals struct {
	Calls  int
	Failed int
}

// ToolUsageGroup is totals for one server.
type ToolUsageGroup struct {
	Name   string
	Calls  int
	Failed int
}

// ToolUsageTool is totals for one server and tool.
type ToolUsageTool struct {
	Server string
	Tool   string
	Calls  int
	Failed int
}

// ToolUsageBucket is executed calls for one server and tool in one time bucket.
type ToolUsageBucket struct {
	Start  time.Time
	Server string
	Tool   string
	Calls  int
}

// ToolUsageTotals returns executed call counts in [from, to).
func (s *Store) ToolUsageTotals(ctx context.Context, from, to time.Time) (ToolUsageTotals, error) {
	var got ToolUsageTotals

	err := s.db.QueryRow(ctx, `
		SELECT count(*)::int,
		       count(*) FILTER (WHERE status IN ('failed', 'unknown'))::int
		FROM tool_calls
		WHERE `+executedToolCalls+`
	`, from, to).Scan(&got.Calls, &got.Failed)
	if err != nil {
		return ToolUsageTotals{}, fmt.Errorf("tool usage totals: %w", err)
	}

	return got, nil
}

// ToolUsageByServer returns totals grouped by server in [from, to).
func (s *Store) ToolUsageByServer(ctx context.Context, from, to time.Time) ([]ToolUsageGroup, error) {
	rows, err := s.db.Query(ctx, `
		SELECT server, count(*)::int,
		       count(*) FILTER (WHERE status IN ('failed', 'unknown'))::int
		FROM tool_calls
		WHERE `+executedToolCalls+`
		GROUP BY server
		ORDER BY count(*) DESC, server
	`, from, to)
	if err != nil {
		return nil, fmt.Errorf("tool usage by server: %w", err)
	}

	out, err := collectScan(rows, "tool usage by server", func(item *ToolUsageGroup) []any {
		return []any{&item.Name, &item.Calls, &item.Failed}
	}, nil)
	if err != nil {
		return nil, err
	}

	if out == nil {
		out = []ToolUsageGroup{}
	}

	return out, nil
}

// ToolUsageByTool returns totals grouped by server and tool in [from, to).
func (s *Store) ToolUsageByTool(ctx context.Context, from, to time.Time) ([]ToolUsageTool, error) {
	rows, err := s.db.Query(ctx, `
		SELECT server, tool, count(*)::int,
		       count(*) FILTER (WHERE status IN ('failed', 'unknown'))::int
		FROM tool_calls
		WHERE `+executedToolCalls+`
		GROUP BY server, tool
		ORDER BY count(*) DESC, server, tool
	`, from, to)
	if err != nil {
		return nil, fmt.Errorf("tool usage by tool: %w", err)
	}

	out, err := collectScan(rows, "tool usage by tool", func(item *ToolUsageTool) []any {
		return []any{&item.Server, &item.Tool, &item.Calls, &item.Failed}
	}, nil)
	if err != nil {
		return nil, err
	}

	if out == nil {
		out = []ToolUsageTool{}
	}

	return out, nil
}

// ToolUsageSeries returns executed calls per UTC bucket, server and tool in [from, to).
func (s *Store) ToolUsageSeries(ctx context.Context, from, to time.Time, bucket string) ([]ToolUsageBucket, error) {
	if bucket != "hour" && bucket != "day" {
		return nil, fmt.Errorf("tool usage bucket must be hour or day")
	}

	rows, err := s.db.Query(ctx, `
		SELECT date_trunc($3, executed_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC',
		       server,
		       tool,
		       count(*)::int
		FROM tool_calls
		WHERE `+executedToolCalls+`
		GROUP BY 1, 2, 3
		ORDER BY 1, 2, 3
	`, from, to, bucket)
	if err != nil {
		return nil, fmt.Errorf("tool usage series: %w", err)
	}

	out, err := collectScan(rows, "tool usage series", func(item *ToolUsageBucket) []any {
		return []any{&item.Start, &item.Server, &item.Tool, &item.Calls}
	}, func(item *ToolUsageBucket) {
		item.Start = item.Start.UTC()
	})
	if err != nil {
		return nil, err
	}

	if out == nil {
		out = []ToolUsageBucket{}
	}

	return out, nil
}
