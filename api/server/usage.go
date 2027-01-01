package api

import (
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/store"
)

const defaultUsageWindow = 7 * 24 * time.Hour

// GetInferenceUsage returns recorded chat and embedding token usage.
func (s *Server) GetInferenceUsage(c fiber.Ctx, params GetInferenceUsageParams) error {
	if s.usage == nil {
		return fiber.NewError(http.StatusInternalServerError, "inference usage is not configured")
	}

	to := time.Now().UTC()
	if params.To != nil {
		to = params.To.UTC()
	}

	from := to.Add(-defaultUsageWindow)
	if params.From != nil {
		from = params.From.UTC()
	}

	if !from.Before(to) {
		return fiber.NewError(http.StatusBadRequest, "from must be before to")
	}

	bucket := "day"
	apiBucket := apitypes.Day
	step := 24 * time.Hour

	if to.Sub(from) <= 48*time.Hour {
		bucket = "hour"
		apiBucket = apitypes.Hour
		step = time.Hour
	}

	ctx := c.Context()

	totals, err := s.usage.InferenceUsageTotals(ctx, from, to)
	if err != nil {
		return err
	}

	byPurpose, err := s.usage.InferenceUsageByPurpose(ctx, from, to)
	if err != nil {
		return err
	}

	byModel, err := s.usage.InferenceUsageByModel(ctx, from, to)
	if err != nil {
		return err
	}

	rawSeries, err := s.usage.InferenceUsageSeries(ctx, from, to, bucket)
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

	recent, err := s.usage.ListRecentInferenceCalls(ctx, from, to, limit+1, after)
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
		From:         from,
		To:           to,
		Bucket:       apiBucket,
		Totals:       toAPIUsageTotals(totals),
		ByPurpose:    toAPIUsageGroups(byPurpose),
		ByModel:      toAPIUsageGroups(byModel),
		Series:       fillUsageSeries(from, to, step, bucket, byPurpose, rawSeries),
		Recent:       toAPIUsageCalls(recent),
		RecentTotal:  totals.Calls,
		RecentCursor: recentCursor,
	})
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

func truncateBucket(t time.Time, bucket string) time.Time {
	t = t.UTC()
	if bucket == "hour" {
		return t.Truncate(time.Hour)
	}

	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
