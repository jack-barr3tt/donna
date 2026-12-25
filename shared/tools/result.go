package tools

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jack-barr3tt/donna/shared/inference"
)

const truncatedNote = "\n\n[cut to the tool result token limit]"

func resultText(res *mcp.CallToolResult) string {
	if res == nil {
		return ""
	}

	var parts []string

	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, t.Text)
			continue
		}

		b, err := json.Marshal(c)
		if err != nil {
			parts = append(parts, fmt.Sprintf("%v", c))
			continue
		}

		parts = append(parts, string(b))
	}

	text := strings.Join(parts, "\n")
	if text == "" && res.StructuredContent != nil {
		b, err := json.Marshal(res.StructuredContent)
		if err == nil {
			text = string(b)
		}
	}

	return text
}

func cutTokens(text string, maxTokens int) string {
	if maxTokens <= 0 {
		return text
	}

	if inference.TokenCount(text) <= maxTokens {
		return text
	}

	keep := maxTokens * 4

	runes := []rune(text)
	if keep > len(runes) {
		keep = len(runes)
	}

	return string(runes[:keep]) + truncatedNote
}

func lowerTrust(server, result string) string {
	if result == "untrusted" || server == "untrusted" {
		return "untrusted"
	}

	if server == "" {
		return "untrusted"
	}

	return server
}

func resultTrust(serverTrust string, own bool, res *mcp.CallToolResult) string {
	trust := serverTrust
	if trust == "" {
		trust = "untrusted"
	}

	if !own || res == nil || res.Meta == nil {
		return trust
	}

	raw, ok := res.Meta["donna/trust"]
	if !ok {
		return trust
	}

	got, _ := raw.(string)

	return lowerTrust(trust, got)
}
