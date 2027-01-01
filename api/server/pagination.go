package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gofiber/fiber/v3"
)

type memorySearchCursor struct {
	Offset int `json:"offset"`
}

const (
	defaultListLimit = 50
	maxListLimit     = 200
)

type listPage struct {
	Limit  int
	Offset int
}

func parseListLimit(limit *int) (int, error) {
	if limit == nil {
		return defaultListLimit, nil
	}

	if *limit < 1 || *limit > maxListLimit {
		return 0, fiber.NewError(http.StatusBadRequest, fmt.Sprintf("limit must be between 1 and %d", maxListLimit))
	}

	return *limit, nil
}

func parseListPage(limit, offset *int) (listPage, error) {
	page := listPage{Limit: defaultListLimit}

	got, err := parseListLimit(limit)
	if err != nil {
		return listPage{}, err
	}

	page.Limit = got

	if offset != nil {
		if *offset < 0 {
			return listPage{}, fiber.NewError(http.StatusBadRequest, "offset must be 0 or greater")
		}

		page.Offset = *offset
	}

	return page, nil
}

func listCursor[C any](raw *string) (*C, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}

	var cursor C
	if err := decodeCursor(*raw, &cursor); err != nil {
		return nil, err
	}

	return &cursor, nil
}

func encodeCursor(v any) (string, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encode cursor: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(body), nil
}

func decodeCursor(raw string, v any) error {
	if raw == "" {
		return fiber.NewError(http.StatusBadRequest, "invalid cursor")
	}

	body, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid cursor")
	}

	if err := json.Unmarshal(body, v); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid cursor")
	}

	return nil
}

func nextCursor(hasMore bool, v any) (*string, error) {
	if !hasMore {
		return nil, nil
	}

	cursor, err := encodeCursor(v)
	if err != nil {
		return nil, err
	}

	return &cursor, nil
}

func trimPage[T any](items []T, limit int) ([]T, bool) {
	if items == nil {
		return []T{}, false
	}

	if len(items) > limit {
		return items[:limit], true
	}

	return items, false
}

func pageAfter[T any](items []T, limit int, cursorOf func(T) any) ([]T, *string, error) {
	items, hasMore := trimPage(items, limit)
	if !hasMore {
		return items, nil, nil
	}

	cursor, err := encodeCursor(cursorOf(items[len(items)-1]))
	if err != nil {
		return nil, nil, err
	}

	return items, &cursor, nil
}

func slicePage[T any](items []T, page listPage) ([]T, bool) {
	if items == nil {
		items = []T{}
	}

	if page.Offset >= len(items) {
		return []T{}, false
	}

	end := page.Offset + page.Limit
	hasMore := end < len(items)

	if end > len(items) {
		end = len(items)
	}

	return items[page.Offset:end], hasMore
}
