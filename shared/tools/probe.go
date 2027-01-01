package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ProbeInput is a candidate MCP server that has not been saved.
type ProbeInput struct {
	URL       string
	Token     string
	Transport string
	Command   string
	Args      []string
	Env       []EnvVar
}

// ProbeResult is what POST /tools/probe returns. It is not saved.
type ProbeResult struct {
	Auth      string
	Transport string
	Tools     []ProbeTool
}

// ProbeTool is one tool published by a candidate MCP server.
type ProbeTool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

// Probe connects to a candidate MCP server, detects auth and lists tools.
func (c *Catalogue) Probe(ctx context.Context, in ProbeInput) (ProbeResult, error) {
	transport := strings.TrimSpace(in.Transport)
	if transport == TransportStdio {
		return c.probeStdio(ctx, in)
	}

	rawURL := strings.TrimSpace(in.URL)

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ProbeResult{}, fmt.Errorf("%w: url must be an http or https URL", ErrInvalid)
	}

	token := strings.TrimSpace(in.Token)

	if transport == TransportSSE {
		return c.probeRemote(ctx, rawURL, token, TransportSSE)
	}

	if transport == TransportStreamableHTTP {
		return c.probeRemote(ctx, rawURL, token, TransportStreamableHTTP)
	}

	got, err := c.probeRemote(ctx, rawURL, token, TransportStreamableHTTP)
	if err == nil {
		return got, nil
	}

	sse, sseErr := c.probeRemote(ctx, rawURL, token, TransportSSE)
	if sseErr == nil {
		return sse, nil
	}

	return ProbeResult{}, err
}

func (c *Catalogue) probeRemote(ctx context.Context, rawURL, token, transport string) (ProbeResult, error) {
	auth, needsAuth, err := detectAuth(ctx, rawURL, c.opt.CallTimeout, transport)
	if err != nil {
		return ProbeResult{}, err
	}

	if needsAuth && token == "" {
		return ProbeResult{Auth: auth, Transport: transport, Tools: []ProbeTool{}}, nil
	}

	s := &server{
		name:      "probe",
		transport: transport,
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

	listed, err := c.listProbeTools(ctx, s, token)
	if err != nil {
		if isAuthError(err) {
			if token == "" {
				if auth == "oauth" {
					return ProbeResult{Auth: "oauth", Transport: transport, Tools: []ProbeTool{}}, nil
				}

				return ProbeResult{Auth: "bearer", Transport: transport, Tools: []ProbeTool{}}, nil
			}

			return ProbeResult{}, fmt.Errorf("connect: unauthorized")
		}

		return ProbeResult{}, err
	}

	return ProbeResult{Auth: auth, Transport: transport, Tools: listed}, nil
}

func (c *Catalogue) probeStdio(ctx context.Context, in ProbeInput) (ProbeResult, error) {
	if strings.TrimSpace(c.opt.MCPRunnerURL) == "" {
		return ProbeResult{}, fmt.Errorf("%w: mcp-runner URL is not configured", ErrInvalid)
	}

	command := strings.TrimSpace(in.Command)
	if command != "npx" && command != "uvx" {
		return ProbeResult{}, fmt.Errorf("%w: command must be npx or uvx", ErrInvalid)
	}

	body, err := json.Marshal(map[string]any{
		"command": command,
		"args":    in.Args,
		"env":     envMap(in.Env),
	})
	if err != nil {
		return ProbeResult{}, fmt.Errorf("encode probe: %w", err)
	}

	base := strings.TrimRight(c.opt.MCPRunnerURL, "/")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/probe", bytes.NewReader(body))
	if err != nil {
		return ProbeResult{}, fmt.Errorf("probe: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: c.opt.CallTimeout}

	resp, err := client.Do(req)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("probe: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return ProbeResult{}, fmt.Errorf("probe: mcp-runner returned %d", resp.StatusCode)
	}

	var started struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&started); err != nil {
		return ProbeResult{}, fmt.Errorf("probe: %w", err)
	}

	if strings.TrimSpace(started.ID) == "" || strings.TrimSpace(started.URL) == "" {
		return ProbeResult{}, fmt.Errorf("probe: mcp-runner returned no URL")
	}

	defer c.stopStdioProbe(started.ID)

	mcpURL := strings.TrimSpace(started.URL)
	if strings.HasPrefix(mcpURL, "/") {
		mcpURL = base + mcpURL
	}

	got, err := c.probeRemote(ctx, mcpURL, "", TransportStreamableHTTP)
	if err != nil {
		return ProbeResult{}, err
	}

	got.Auth = "none"
	got.Transport = TransportStdio

	return got, nil
}

func (c *Catalogue) stopStdioProbe(id string) {
	req, err := http.NewRequest(http.MethodDelete, strings.TrimRight(c.opt.MCPRunnerURL, "/")+"/probes/"+id, nil)
	if err != nil {
		return
	}

	client := &http.Client{Timeout: c.opt.CallTimeout}

	resp, err := client.Do(req)
	if err != nil {
		return
	}

	_ = resp.Body.Close()
}

func envMap(in []EnvVar) map[string]string {
	out := make(map[string]string, len(in))
	for _, item := range in {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}

		out[name] = item.Value
	}

	return out
}

func (c *Catalogue) listProbeTools(ctx context.Context, s *server, token string) ([]ProbeTool, error) {
	transport, err := c.transport(ctx, s, token)
	if err != nil {
		return nil, err
	}

	client := mcpClient()

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = session.Close() }()

	var tools []ProbeTool

	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, fmt.Errorf("list tools: %w", err)
		}

		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("schema for %s: %w", tool.Name, err)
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

	return tools, nil
}

func detectAuth(ctx context.Context, rawURL string, timeout time.Duration, transport string) (string, bool, error) {
	client := &http.Client{Timeout: timeout}

	var req *http.Request

	var err error
	if transport == TransportSSE {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return "", false, fmt.Errorf("probe: %w", err)
		}

		req.Header.Set("Accept", "text/event-stream")
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"donna","version":"v0.0.1"}}}`))
		if err != nil {
			return "", false, fmt.Errorf("probe: %w", err)
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
	}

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
