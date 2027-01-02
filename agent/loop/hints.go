package agent

import (
	"context"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/jack-barr3tt/donna/shared/tools"
)

const (
	hintQueryMaxRunes = 4000
	relevantToolLimit = 3
)

// HintsFunc returns memory theme terms for query text.
type HintsFunc func(ctx context.Context, text string) ([]string, error)

func hintQuery(thread Thread) string {
	parts := make([]string, 0)

	if thread.Parent != nil {
		parts = append(parts, userBodies(*thread.Parent)...)
	}

	parts = append(parts, userBodies(thread)...)

	return capTail(strings.Join(parts, "\n"), hintQueryMaxRunes)
}

func userBodies(thread Thread) []string {
	out := make([]string, 0)

	for _, message := range thread.Messages {
		if message.Role != "user" {
			continue
		}

		body := strings.TrimSpace(message.Body)
		if body == "" {
			continue
		}

		out = append(out, body)
	}

	return out
}

func capTail(text string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(text) <= maxRunes {
		return text
	}

	runes := []rune(text)

	return string(runes[len(runes)-maxRunes:])
}

func (r *Runner) memoryHints(ctx context.Context, query string) []string {
	if r.hints == nil || strings.TrimSpace(query) == "" {
		return nil
	}

	got, err := r.hints(ctx, query)
	if err != nil {
		slog.Error("memory hints", "err", err)

		return nil
	}

	return got
}

func recommendedTools(query string, listed []tools.Tool) []tools.Tool {
	return tools.Relevant(query, listed, relevantToolLimit)
}
