package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ProbeResult is what POST /tools/probe returns. It is not saved.
type ProbeResult struct {
	Auth  string
	Tools []ProbeTool
}

// ProbeTool is one tool published by a candidate MCP server.
type ProbeTool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

// Probe connects to a candidate HTTP MCP URL, detects auth and lists tools.
func (c *Catalogue) Probe(ctx context.Context, rawURL, token string) (ProbeResult, error) {
	rawURL = strings.TrimSpace(rawURL)

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ProbeResult{}, fmt.Errorf("%w: url must be an http or https URL", ErrInvalid)
	}

	token = strings.TrimSpace(token)

	auth, needsAuth, err := detectAuth(ctx, rawURL, c.opt.CallTimeout)
	if err != nil {
		return ProbeResult{}, err
	}

	if needsAuth && token == "" {
		return ProbeResult{Auth: auth, Tools: []ProbeTool{}}, nil
	}

	s := &server{
		name:      "probe",
		transport: "http",
		url:       rawURL,
		authType:  "none",
		tools:     make(map[string]listedTool),
	}
	if token != "" {
		s.authType = "bearer"
		auth = "bearer"
	} else if auth == "" {
		auth = "none"
	}

	transport, err := c.transport(ctx, s, token)
	if err != nil {
		return ProbeResult{}, err
	}

	client := mcpClient()

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		if isAuthError(err) {
			if token == "" {
				if auth == "oauth" {
					return ProbeResult{Auth: "oauth", Tools: []ProbeTool{}}, nil
				}

				return ProbeResult{Auth: "bearer", Tools: []ProbeTool{}}, nil
			}

			return ProbeResult{}, fmt.Errorf("connect: unauthorized")
		}

		return ProbeResult{}, fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = session.Close() }()

	var tools []ProbeTool

	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return ProbeResult{}, fmt.Errorf("list tools: %w", err)
		}

		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			return ProbeResult{}, fmt.Errorf("schema for %s: %w", tool.Name, err)
		}

		tools = append(tools, ProbeTool{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: schema,
		})
	}

	if tools == nil {
		tools = []ProbeTool{}
	}

	return ProbeResult{Auth: auth, Tools: tools}, nil
}

func detectAuth(ctx context.Context, rawURL string, timeout time.Duration) (string, bool, error) {
	client := &http.Client{Timeout: timeout}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"donna","version":"v0.0.1"}}}`))
	if err != nil {
		return "", false, fmt.Errorf("probe: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := client.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("probe: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		if looksLikeOAuth(ctx, client, rawURL, resp.Header) {
			return "oauth", true, nil
		}

		return "bearer", true, nil
	}

	// MCP servers may publish OAuth metadata even when initialize succeeds
	// without credentials.
	if looksLikeOAuth(ctx, client, rawURL, resp.Header) {
		return "oauth", true, nil
	}

	return "none", false, nil
}

func isAuthError(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())

	return strings.Contains(msg, "401") ||
		strings.Contains(msg, "403") ||
		strings.Contains(msg, "unauthorized") ||
		strings.Contains(msg, "forbidden")
}
