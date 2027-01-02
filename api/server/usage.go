package api

import (
	"net/http"
	"sort"
	"time"

	"github.com/gofiber/fiber/v3"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/store"
)

const defaultUsageWindow = 7 * 24 * time.Hour

type usageWindow struct {
	from   time.Time
	to     time.Time
	bucket string
	step   time.Duration
}

func parseUsageWindow(fromParam, toParam *time.Time) (usageWindow, error) {
	to := time.Now().UTC()
	if toParam != nil {
		to = toParam.UTC()
	}

	from := to.Add(-defaultUsageWindow)
	if fromParam != nil {
		from = fromParam.UTC()
	}

	if !from.Before(to) {
		return usageWindow{}, fiber.NewError(http.StatusBadRequest, "from must be before to")
	}

	got := usageWindow{
		from:   from,
		to:     to,
		bucket: "day",
		step:   24 * time.Hour,
	}

	if to.Sub(from) <= 48*time.Hour {
		got.bucket = "hour"
		got.step = time.Hour
	}

	return got, nil
}

// GetInferenceUsage returns recorded chat and embedding token usage.
func (s *Server) GetInferenceUsage(c fiber.Ctx, params GetInferenceUsageParams) error {
	if s.usage == nil {
		return fiber.NewError(http.StatusInternalServerError, "inference usage is not configured")
	}

	window, err := parseUsageWindow(params.From, params.To)
	if err != nil {
		return err
	}

	apiBucket := apitypes.InferenceUsageBucketDay
	if window.bucket == "hour" {
		apiBucket = apitypes.InferenceUsageBucketHour
	}

	ctx := c.Context()

	totals, err := s.usage.InferenceUsageTotals(ctx, window.from, window.to)
	if err != nil {
		return err
	}

	byPurpose, err := s.usage.InferenceUsageByPurpose(ctx, window.from, window.to)
	if err != nil {
		return err
	}

	byModel, err := s.usage.InferenceUsageByModel(ctx, window.from, window.to)
	if err != nil {
		return err
	}

	rawSeries, err := s.usage.InferenceUsageSeries(ctx, window.from, window.to, window.bucket)
	if err != nil {
		return err
	}

	limit, err := parseListLimit(params.Limit)
	if err != nil {
		return err
	}

	after, err := listCursor[store.InferenceCallAfter](params.Cursor)
	if err != nil {
		return err
	}

	recent, err := s.usage.ListRecentInferenceCalls(ctx, window.from, window.to, limit+1, after)
	if err != nil {
		return err
	}

	recent, recentCursor, err := pageAfter(recent, limit, func(call store.InferenceCall) any {
		return store.InferenceCallAfter{CreatedAt: call.CreatedAt, ID: call.ID}
	})
	if err != nil {
		return err
	}

	return c.Status(http.StatusOK).JSON(apitypes.InferenceUsage{
		From:         window.from,
		To:           window.to,
		Bucket:       apiBucket,
		Totals:       toAPIUsageTotals(totals),
		ByPurpose:    toAPIUsageGroups(byPurpose),
		ByModel:      toAPIUsageGroups(byModel),
		Series:       fillUsageSeries(window.from, window.to, window.step, window.bucket, byPurpose, rawSeries),
		Recent:       toAPIUsageCalls(recent),
		RecentTotal:  totals.Calls,
		RecentCursor: recentCursor,
	})
}

// GetToolUsage returns recorded MCP server and tool call counts.
func (s *Server) GetToolUsage(c fiber.Ctx, params GetToolUsageParams) error {
	if s.usage == nil {
		return fiber.NewError(http.StatusInternalServerError, "tool usage is not configured")
	}

	window, err := parseUsageWindow(params.From, params.To)
	if err != nil {
		return err
	}

	apiBucket := apitypes.ToolUsageBucketDay
	if window.bucket == "hour" {
		apiBucket = apitypes.ToolUsageBucketHour
	}

	ctx := c.Context()

	totals, err := s.usage.ToolUsageTotals(ctx, window.from, window.to)
	if err != nil {
		return err
	}

	byServer, err := s.usage.ToolUsageByServer(ctx, window.from, window.to)
	if err != nil {
		return err
	}

	byTool, err := s.usage.ToolUsageByTool(ctx, window.from, window.to)
	if err != nil {
		return err
	}

	rawSeries, err := s.usage.ToolUsageSeries(ctx, window.from, window.to, window.bucket)
	if err != nil {
		return err
	}

	servers, err := s.usage.ListToolServers(ctx)
	if err != nil {
		return err
	}

	storedTools, err := s.usage.ListAllToolServerTools(ctx)
	if err != nil {
		return err
	}

	usedTools := byTool
	byServer = includeUnusedServers(byServer, servers)
	byTool = includeUnusedTools(byTool, storedTools)

	return c.Status(http.StatusOK).JSON(apitypes.ToolUsage{
		From:     window.from,
		To:       window.to,
		Bucket:   apiBucket,
		Totals:   apitypes.ToolUsageTotals{Calls: totals.Calls, Failed: totals.Failed},
		ByServer: toAPIToolUsageGroups(byServer),
		ByTool:   toAPIToolUsageTools(byTool),
		Series:   fillToolUsageSeries(window.from, window.to, window.step, window.bucket, usedTools, rawSeries),
	})
}

func includeUnusedServers(used []store.ToolUsageGroup, servers []store.ToolServer) []store.ToolUsageGroup {
	seen := make(map[string]struct{}, len(used))
	for _, item := range used {
		seen[item.Name] = struct{}{}
	}

	out := append([]store.ToolUsageGroup{}, used...)

	for _, server := range servers {
		if _, ok := seen[server.Name]; ok {
			continue
		}

		out = append(out, store.ToolUsageGroup{Name: server.Name})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Calls != out[j].Calls {
			return out[i].Calls > out[j].Calls
		}

		return out[i].Name < out[j].Name
	})

	return out
}

func includeUnusedTools(used []store.ToolUsageTool, stored []store.ToolServerToolName) []store.ToolUsageTool {
	seen := make(map[string]struct{}, len(used))
	for _, item := range used {
		seen[item.Server+"\x00"+item.Tool] = struct{}{}
	}

	out := append([]store.ToolUsageTool{}, used...)

	for _, tool := range stored {
		key := tool.Server + "\x00" + tool.Tool
		if _, ok := seen[key]; ok {
			continue
		}

		out = append(out, store.ToolUsageTool{Server: tool.Server, Tool: tool.Tool})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Calls != out[j].Calls {
			return out[i].Calls > out[j].Calls
		}

		if out[i].Server != out[j].Server {
			return out[i].Server < out[j].Server
		}

		return out[i].Tool < out[j].Tool
	})

	return out
}

func toAPIUsageTotals(got store.InferenceUsageTotals) apitypes.InferenceUsageTotals {
	return apitypes.InferenceUsageTotals{
		Calls:            got.Calls,
		PromptTokens:     got.PromptTokens,
		CompletionTokens: got.CompletionTokens,
		TotalTokens:      got.TotalTokens,
		CachedTokens:     got.CachedTokens,
		ReasoningTokens:  got.ReasoningTokens,
	}
}

func toAPIUsageGroups(items []store.InferenceUsageGroup) []apitypes.InferenceUsageGroup {
	out := make([]apitypes.InferenceUsageGroup, 0, len(items))
	for _, item := range items {
		out = append(out, apitypes.InferenceUsageGroup{
			Name:             item.Name,
			Calls:            item.Calls,
			PromptTokens:     item.PromptTokens,
			CompletionTokens: item.CompletionTokens,
			TotalTokens:      item.TotalTokens,
		})
	}

	return out
}

func toAPIUsageCalls(items []store.InferenceCall) []apitypes.InferenceUsageCall {
	out := make([]apitypes.InferenceUsageCall, 0, len(items))
	for _, item := range items {
		call := apitypes.InferenceUsageCall{
			Id:               openapi_types.UUID(item.ID),
			CreatedAt:        item.CreatedAt,
			Kind:             apitypes.InferenceUsageCallKind(item.Kind),
			Purpose:          item.Purpose,
			Model:            item.Model,
			PromptTokens:     item.PromptTokens,
			CompletionTokens: item.CompletionTokens,
			TotalTokens:      item.TotalTokens,
			CachedTokens:     item.CachedTokens,
			ReasoningTokens:  item.ReasoningTokens,
			LatencyMs:        item.LatencyMS,
			Ok:               item.OK,
			Error:            item.Error,
		}
		if item.ThreadID != nil {
			id := openapi_types.UUID(*item.ThreadID)
			call.ThreadId = &id
		}

		if item.MemoryID != nil {
			id := openapi_types.UUID(*item.MemoryID)
			call.MemoryId = &id
		}

		out = append(out, call)
	}

	return out
}

func toAPIToolUsageGroups(items []store.ToolUsageGroup) []apitypes.ToolUsageGroup {
	out := make([]apitypes.ToolUsageGroup, 0, len(items))
	for _, item := range items {
		out = append(out, apitypes.ToolUsageGroup{
			Name:   item.Name,
			Calls:  item.Calls,
			Failed: item.Failed,
		})
	}

	return out
}

func toAPIToolUsageTools(items []store.ToolUsageTool) []apitypes.ToolUsageTool {
	out := make([]apitypes.ToolUsageTool, 0, len(items))
	for _, item := range items {
		out = append(out, apitypes.ToolUsageTool{
			Server: item.Server,
			Tool:   item.Tool,
			Calls:  item.Calls,
			Failed: item.Failed,
		})
	}

	return out
}

func fillUsageSeries(from, to time.Time, step time.Duration, bucket string, purposes []store.InferenceUsageGroup, raw []store.InferenceUsageBucket) []apitypes.InferenceUsageSeriesPoint {
	if len(purposes) == 0 {
		return []apitypes.InferenceUsageSeriesPoint{}
	}

	counts := make(map[time.Time]map[string]int, len(raw))
	for _, point := range raw {
		start := point.Start.UTC()
		if counts[start] == nil {
			counts[start] = map[string]int{}
		}

		counts[start][point.Purpose] = point.TotalTokens
	}

	start := truncateBucket(from, bucket)
	out := make([]apitypes.InferenceUsageSeriesPoint, 0)

	for t := start; t.Before(to); t = t.Add(step) {
		for _, purpose := range purposes {
			tokens := 0
			if counts[t] != nil {
				tokens = counts[t][purpose.Name]
			}

			out = append(out, apitypes.InferenceUsageSeriesPoint{
				Start:       t,
				Purpose:     purpose.Name,
				TotalTokens: tokens,
			})
		}
	}

	return out
}

func fillToolUsageSeries(from, to time.Time, step time.Duration, bucket string, tools []store.ToolUsageTool, raw []store.ToolUsageBucket) []apitypes.ToolUsageSeriesPoint {
	if len(tools) == 0 {
		return []apitypes.ToolUsageSeriesPoint{}
	}

	counts := make(map[time.Time]map[string]int, len(raw))
	for _, point := range raw {
		start := point.Start.UTC()
		if counts[start] == nil {
			counts[start] = map[string]int{}
		}

		counts[start][point.Server+"\x00"+point.Tool] = point.Calls
	}

	start := truncateBucket(from, bucket)
	out := make([]apitypes.ToolUsageSeriesPoint, 0)

	for t := start; t.Before(to); t = t.Add(step) {
		for _, tool := range tools {
			calls := 0
			key := tool.Server + "\x00" + tool.Tool

			if counts[t] != nil {
				calls = counts[t][key]
			}

			out = append(out, apitypes.ToolUsageSeriesPoint{
				Start:  t,
				Server: tool.Server,
				Tool:   tool.Tool,
				Calls:  calls,
			})
		}
	}

	return out
}

func truncateBucket(t time.Time, bucket string) time.Time {
	t = t.UTC()
	if bucket == "hour" {
		return t.Truncate(time.Hour)
	}

	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
