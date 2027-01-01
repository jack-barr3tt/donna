package agent

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/tools"
)

const (
	replayResultMaxTokens = 200
	replayCutNote         = "\n[earlier result cut]"
	maxReplayIDs          = 40
	maxReplayIDRunes      = 80
	catalogueServer       = "catalogue"
	catalogueDescribe     = "describe"
)

var (
	uuidPattern   = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	jsonIDPattern = regexp.MustCompile(`(?i)"(?:id|uuid|sha|node_id|number|key|gid|[A-Za-z0-9]+[_-]id)"\s*:\s*(?:"([^"]{1,80})"|(-?\d+))`)
)

func replayResult(call Call, compact bool) string {
	if !compact || keepFullReplay(call) {
		return call.Result
	}

	if inference.TokenCount(call.Result) <= replayResultMaxTokens {
		return call.Result
	}

	excerpt := cutReplay(call.Result, replayResultMaxTokens)
	ids := extractIDs(call.Result)

	var b strings.Builder
	b.WriteString(excerpt)
	b.WriteString(replayCutNote)

	if len(ids) > 0 {
		b.WriteString("\nids: ")
		b.WriteString(strings.Join(ids, ", "))
	}

	return b.String()
}

func resultCut(call Call, compact bool) bool {
	if !compact || keepFullReplay(call) || call.Result == "" {
		return false
	}

	return inference.TokenCount(call.Result) > replayResultMaxTokens
}

func keepFullReplay(call Call) bool {
	return call.Server == catalogueServer && call.Tool == catalogueDescribe
}

func lastAgentWithCalls(messages []Message) int {
	last := -1
	index := 0

	for _, msg := range messages {
		if msg.Role != "agent" {
			continue
		}

		if len(msg.Calls) > 0 {
			last = index
		}

		index++
	}

	return last
}

func compactAgent(messages []Message, index int, compactAll bool) bool {
	if compactAll {
		return true
	}

	return index != lastAgentWithCalls(messages)
}

func toolIsPure(listed []tools.Tool, server, name string) bool {
	for _, tool := range listed {
		if tool.Server == server && tool.Name == name {
			return tool.Access == tools.AccessPure
		}
	}

	return false
}

func cutReplay(text string, maxTokens int) string {
	if maxTokens <= 0 || inference.TokenCount(text) <= maxTokens {
		return text
	}

	keep := maxTokens * 4

	runes := []rune(text)
	if keep > len(runes) {
		keep = len(runes)
	}

	return string(runes[:keep])
}

func extractIDs(result string) []string {
	seen := map[string]bool{}

	var ids []string

	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || utf8.RuneCountInString(id) > maxReplayIDRunes {
			return
		}

		if len(ids) >= maxReplayIDs {
			return
		}

		seen[id] = true
		ids = append(ids, id)
	}

	var decoded any
	if err := json.Unmarshal([]byte(result), &decoded); err == nil {
		collectJSONIDs(decoded, add)
	} else {
		for _, match := range jsonIDPattern.FindAllStringSubmatch(result, -1) {
			if match[1] != "" {
				add(match[1])
				continue
			}

			add(match[2])
		}
	}

	for _, id := range uuidPattern.FindAllString(result, -1) {
		add(id)
	}

	return ids
}

func collectJSONIDs(value any, add func(string)) {
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}

		sort.Strings(keys)

		for _, key := range keys {
			child := typed[key]
			if isIDKey(key) {
				if id := scalarID(child); id != "" {
					add(id)
				}
			}

			collectJSONIDs(child, add)
		}
	case []any:
		for _, child := range typed {
			collectJSONIDs(child, add)
		}
	}
}

func isIDKey(key string) bool {
	lower := strings.ToLower(key)
	switch lower {
	case "id", "uuid", "sha", "node_id", "number", "key", "gid":
		return true
	}

	if strings.HasSuffix(lower, "_id") || strings.HasSuffix(lower, "-id") {
		return true
	}

	return strings.HasSuffix(key, "Id") || strings.HasSuffix(key, "ID")
}

func scalarID(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}

		return strconv.FormatFloat(typed, 'f', -1, 64)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}
