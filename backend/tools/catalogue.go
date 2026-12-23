package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jack-barr3tt/donna/backend/config"
)

const (
	defaultCallTimeout     = 30 * time.Second
	defaultReconnectEvery  = 2 * time.Second
	defaultPingTimeout     = 2 * time.Second
	defaultResultMaxTokens = 2000
	metaCaptureID          = "donna/capture_id"
	metaCallID             = "donna/call_id"
	metaApproved           = "donna/approved"
	metaTrust              = "donna/trust"
	metaURLs               = "donna/urls"
)

// Allow is the classification of one tool on one of Donna's own servers.
type Allow struct {
	Access   string
	Approval string
}

// OwnServer is one of Donna's MCP servers, registered in-process.
type OwnServer struct {
	Name  string
	Trust string
	Note  string
	Tools map[string]Allow
	MCP   *mcp.Server
}

// Options configures a Catalogue.
type Options struct {
	Servers         map[string]config.ToolServer
	ResultMaxTokens int
	CallTimeout     time.Duration
	ReconnectEvery  time.Duration
	PingTimeout     time.Duration
}

// Catalogue connects to MCP servers, keeps the allow-list, and implements
// Reader and Executor.
type Catalogue struct {
	opt Options

	mu      sync.Mutex
	servers map[string]*server
	closed  bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

type server struct {
	name      string
	enabled   bool
	own       bool
	trust     Trust
	note      string
	allow     map[string]classified
	transport string
	url       string
	command   string
	authType  string
	tokenEnv  string
	mcpServer *mcp.Server

	mu        sync.Mutex
	sessionMu sync.RWMutex
	session   *mcp.ClientSession
	healthy   bool
	err       string
	tools     map[string]listedTool
}

type classified struct {
	access         Access
	approval       string
	approvalSource string
}

type listedTool struct {
	name        string
	description string
	schema      json.RawMessage
	classified  classified
}

// New returns a catalogue. Call Start to connect.
func New(opt Options) *Catalogue {
	if opt.ResultMaxTokens <= 0 {
		opt.ResultMaxTokens = defaultResultMaxTokens
	}

	if opt.CallTimeout <= 0 {
		opt.CallTimeout = defaultCallTimeout
	}

	if opt.ReconnectEvery <= 0 {
		opt.ReconnectEvery = defaultReconnectEvery
	}

	if opt.PingTimeout <= 0 {
		opt.PingTimeout = defaultPingTimeout
	}

	c := &Catalogue{
		opt:     opt,
		servers: make(map[string]*server),
	}
	for name, cfg := range opt.Servers {
		c.servers[name] = externalServer(name, cfg)
	}

	return c
}

func externalServer(name string, cfg config.ToolServer) *server {
	trust := TrustUntrusted
	if cfg.Trust == string(TrustTrusted) {
		trust = TrustTrusted
	}

	s := &server{
		name:      name,
		enabled:   cfg.Enabled,
		trust:     trust,
		note:      cfg.Note,
		allow:     classifyAllow(cfg.Tools, false),
		transport: cfg.Transport,
		url:       cfg.URL,
		command:   cfg.Command,
		authType:  cfg.Auth.Type,
		tokenEnv:  cfg.Auth.TokenEnv,
		tools:     make(map[string]listedTool),
	}
	if !cfg.Enabled {
		s.err = "disabled"
	}

	return s
}

func classifyAllow(tools map[string]config.ToolAllow, own bool) map[string]classified {
	out := make(map[string]classified, len(tools))
	for name, allow := range tools {
		out[name] = classify(allow.Access, allow.Approval, own)
	}

	return out
}

func classifyOwn(tools map[string]Allow) map[string]classified {
	out := make(map[string]classified, len(tools))
	for name, allow := range tools {
		out[name] = classify(allow.Access, allow.Approval, true)
	}

	return out
}

func classify(access, approval string, own bool) classified {
	c := classified{access: AccessImpure, approval: "manual", approvalSource: "default"}
	if access == string(AccessPure) {
		c.access = AccessPure
		c.approval = ""
		c.approvalSource = ""

		return c
	}

	if approval == "auto" || approval == "manual" {
		c.approval = approval
		if own {
			c.approvalSource = "code"
		} else {
			c.approvalSource = "config"
		}
	} else if own {
		c.approvalSource = "code"
	}

	return c
}

// RegisterOwn adds one of Donna's in-process servers. Call before or after Start.
func (c *Catalogue) RegisterOwn(own OwnServer) error {
	if strings.TrimSpace(own.Name) == "" {
		return fmt.Errorf("own server name is required")
	}

	if own.MCP == nil {
		return fmt.Errorf("own server %s has no MCP server", own.Name)
	}

	trust := TrustTrusted
	if own.Trust == string(TrustUntrusted) {
		trust = TrustUntrusted
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.servers[own.Name]; exists {
		return fmt.Errorf("tool server %s is already registered", own.Name)
	}

	c.servers[own.Name] = &server{
		name:      own.Name,
		enabled:   true,
		own:       true,
		trust:     trust,
		note:      own.Note,
		allow:     classifyOwn(own.Tools),
		transport: "inprocess",
		mcpServer: own.MCP,
		tools:     make(map[string]listedTool),
	}

	return nil
}

// Start connects to every enabled server and begins health checks.
func (c *Catalogue) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return fmt.Errorf("catalogue is closed")
	}

	runCtx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	servers := c.snapshotServers()
	c.mu.Unlock()

	for _, s := range servers {
		if !s.enabled {
			continue
		}

		c.connect(ctx, s)
	}

	c.wg.Add(1)
	go c.watch(runCtx)

	return nil
}

// Close stops health checks and disconnects every server.
func (c *Catalogue) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}

	c.closed = true
	cancel := c.cancel
	servers := c.snapshotServers()
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	c.wg.Wait()

	for _, s := range servers {
		if err := s.closeSession(); err != nil {
			slog.Warn("close tool server session", "server", s.name, "err", err)
		}
	}

	return nil
}

func (c *Catalogue) snapshotServers() []*server {
	out := make([]*server, 0, len(c.servers))
	for _, s := range c.servers {
		out = append(out, s)
	}

	return out
}

func (c *Catalogue) watch(ctx context.Context) {
	defer c.wg.Done()

	ticker := time.NewTicker(c.opt.ReconnectEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.mu.Lock()
			servers := c.snapshotServers()
			c.mu.Unlock()

			for _, s := range servers {
				if !s.enabled {
					continue
				}

				c.check(ctx, s)
			}
		}
	}
}

func (c *Catalogue) check(ctx context.Context, s *server) {
	s.mu.Lock()
	session := s.session
	healthy := s.healthy
	s.mu.Unlock()

	if session == nil || !healthy {
		c.connect(ctx, s)
		return
	}

	pingCtx, cancel := context.WithTimeout(ctx, c.opt.PingTimeout)
	defer cancel()

	s.sessionMu.Lock()
	err := session.Ping(pingCtx, nil)
	s.sessionMu.Unlock()

	if err != nil && !pingUnsupported(err) {
		s.markDown(fmt.Sprintf("ping failed: %v", err))
		_ = s.closeSession()
	}
}

func pingUnsupported(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())

	return strings.Contains(msg, "ping") && strings.Contains(msg, "not supported")
}

func (c *Catalogue) connect(ctx context.Context, s *server) {
	if err := s.closeSession(); err != nil {
		slog.Warn("close tool server session", "server", s.name, "err", err)
	}

	session, listed, err := c.dial(ctx, s)
	if err != nil {
		s.markDown(err.Error())
		slog.Warn("tool server unhealthy", "server", s.name, "err", err)

		return
	}

	s.mu.Lock()
	s.session = session
	s.healthy = true
	s.err = ""
	s.tools = listed
	s.mu.Unlock()
}

func (c *Catalogue) dial(ctx context.Context, s *server) (*mcp.ClientSession, map[string]listedTool, error) {
	transport, err := c.transport(s)
	if err != nil {
		return nil, nil, err
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "donna", Version: "v0.0.1"}, nil)

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("connect: %w", err)
	}

	listed, err := c.loadTools(ctx, s, session)
	if err != nil {
		_ = session.Close()
		return nil, nil, err
	}

	return session, listed, nil
}

func (c *Catalogue) transport(s *server) (mcp.Transport, error) {
	switch s.transport {
	case "inprocess":
		if s.mcpServer == nil {
			return nil, fmt.Errorf("in-process server is missing")
		}

		clientTransport, serverTransport := mcp.NewInMemoryTransports()
		if _, err := s.mcpServer.Connect(context.Background(), serverTransport, nil); err != nil {
			return nil, fmt.Errorf("connect in-process server: %w", err)
		}

		return clientTransport, nil
	case "http":
		httpClient := &http.Client{Timeout: c.opt.CallTimeout}

		if s.authType == "google" {
			return nil, fmt.Errorf("google auth is not available yet")
		}

		if s.authType == "bearer" {
			token := strings.TrimSpace(os.Getenv(s.tokenEnv))
			if token == "" {
				return nil, fmt.Errorf("environment variable %s is empty", s.tokenEnv)
			}

			httpClient.Transport = bearerRoundTripper{token: token, base: http.DefaultTransport}
		}

		return &mcp.StreamableClientTransport{
			Endpoint:             s.url,
			HTTPClient:           httpClient,
			MaxRetries:           -1,
			DisableStandaloneSSE: true,
		}, nil
	case "stdio":
		argv, err := splitCommand(s.command)
		if err != nil {
			return nil, err
		}

		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = os.Environ()

		return &mcp.CommandTransport{Command: cmd}, nil
	default:
		return nil, fmt.Errorf("unknown transport %q", s.transport)
	}
}

func (c *Catalogue) loadTools(ctx context.Context, s *server, session *mcp.ClientSession) (map[string]listedTool, error) {
	found := make(map[string]*mcp.Tool)

	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, fmt.Errorf("list tools: %w", err)
		}

		found[tool.Name] = tool
	}

	listed := make(map[string]listedTool, len(s.allow))

	var missing []string

	for name, class := range s.allow {
		tool, ok := found[name]
		if !ok {
			missing = append(missing, name)
			continue
		}

		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("schema for %s: %w", name, err)
		}

		if class.access == AccessPure && destructiveHint(tool) {
			slog.Warn("tool marked pure is hinted as destructive", "server", s.name, "tool", name)
		}

		listed[name] = listedTool{
			name:        tool.Name,
			description: tool.Description,
			schema:      schema,
			classified:  class,
		}
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("server is missing listed tools: %s", strings.Join(missing, ", "))
	}

	return listed, nil
}

func destructiveHint(tool *mcp.Tool) bool {
	if tool == nil || tool.Annotations == nil || tool.Annotations.DestructiveHint == nil {
		return false
	}

	return *tool.Annotations.DestructiveHint
}

func (s *server) markDown(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.healthy = false
	s.err = msg
	s.tools = make(map[string]listedTool)
}

func (s *server) closeSession() error {
	s.mu.Lock()
	session := s.session
	s.session = nil
	s.mu.Unlock()

	if session == nil {
		return nil
	}

	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()

	return session.Close()
}

// List implements Reader. Tools on a down server are omitted.
func (c *Catalogue) List() []Tool {
	c.mu.Lock()
	servers := c.snapshotServers()
	c.mu.Unlock()

	var out []Tool

	for _, s := range servers {
		s.mu.Lock()
		if s.healthy {
			for _, tool := range s.tools {
				out = append(out, Tool{
					Server:      s.name,
					Name:        tool.name,
					Description: tool.description,
					InputSchema: append(json.RawMessage(nil), tool.schema...),
					Access:      tool.classified.access,
					Approval:    tool.classified.approval,
					Trust:       s.trust,
					Note:        s.note,
				})
			}
		}
		s.mu.Unlock()
	}

	return out
}

// Status returns every configured or registered server, including unhealthy ones.
func (c *Catalogue) Status() []ServerStatus {
	c.mu.Lock()
	servers := c.snapshotServers()
	c.mu.Unlock()

	out := make([]ServerStatus, 0, len(servers))
	for _, s := range servers {
		s.mu.Lock()

		st := ServerStatus{
			Name:    s.name,
			Enabled: s.enabled,
			Healthy: s.healthy,
			Error:   s.err,
			Trust:   s.trust,
			Note:    s.note,
			Own:     s.own,
		}
		for name, class := range s.allow {
			item := ToolStatus{
				Name:           name,
				Access:         class.access,
				Approval:       class.approval,
				ApprovalSource: class.approvalSource,
			}
			if tool, ok := s.tools[name]; ok {
				item.Description = tool.description
			}

			st.Tools = append(st.Tools, item)
		}
		s.mu.Unlock()

		out = append(out, st)
	}

	return out
}

// Call runs a tool. Prefer Reader.Call and Executor.Call, which enforce access.
func (c *Catalogue) Call(ctx context.Context, call Call) (Result, error) {
	return c.invoke(ctx, call, "")
}

func (c *Catalogue) invoke(ctx context.Context, call Call, want Access) (Result, error) {
	s, tool, err := c.lookup(call.Server, call.Tool)
	if err != nil {
		return Result{}, err
	}

	if want == AccessPure && tool.classified.access != AccessPure {
		return Result{}, fmt.Errorf("%w: %s/%s", ErrImpure, call.Server, call.Tool)
	}

	if want == AccessImpure && tool.classified.access != AccessImpure {
		return Result{}, fmt.Errorf("%w: %s/%s", ErrPure, call.Server, call.Tool)
	}

	s.mu.Lock()
	session := s.session
	healthy := s.healthy
	own := s.own
	trust := s.trust
	s.mu.Unlock()

	if !healthy || session == nil {
		return Result{}, &CallError{Kind: FailureNeverSent, Err: ErrServerDown}
	}

	args, err := decodeArgs(call.Arguments)
	if err != nil {
		return Result{}, &CallError{Kind: FailureNeverSent, Err: err}
	}

	params := &mcp.CallToolParams{Name: call.Tool, Arguments: args}
	if own {
		params.Meta = callMeta(call.Context)
	}

	callCtx, cancel := context.WithTimeout(ctx, c.opt.CallTimeout)
	defer cancel()

	s.sessionMu.RLock()

	res, err := session.CallTool(callCtx, params)

	s.sessionMu.RUnlock()

	if err != nil {
		kind := classifyCallError(err)
		if kind == FailureUnknown || kind == FailureNeverSent {
			s.markDown(err.Error())
			_ = s.closeSession()
		}

		return Result{}, &CallError{Kind: kind, Err: err}
	}

	text := cutTokens(resultText(res), c.opt.ResultMaxTokens)
	out := Result{
		Text:    text,
		Trust:   Trust(resultTrust(string(trust), own, res)),
		IsError: res != nil && res.IsError,
	}

	return out, nil
}

func (c *Catalogue) lookup(serverName, toolName string) (*server, listedTool, error) {
	c.mu.Lock()
	s, ok := c.servers[serverName]
	c.mu.Unlock()

	if !ok {
		return nil, listedTool{}, fmt.Errorf("%w: %s/%s", ErrUnknownTool, serverName, toolName)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.enabled {
		return nil, listedTool{}, &CallError{Kind: FailureNeverSent, Err: fmt.Errorf("server %s is disabled", serverName)}
	}

	if !s.healthy {
		return nil, listedTool{}, &CallError{Kind: FailureNeverSent, Err: ErrServerDown}
	}

	tool, ok := s.tools[toolName]
	if !ok {
		return nil, listedTool{}, fmt.Errorf("%w: %s/%s", ErrUnknownTool, serverName, toolName)
	}

	return s, tool, nil
}

func decodeArgs(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}

	var args any
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, fmt.Errorf("arguments: %w", err)
	}

	return args, nil
}

func callMeta(ctx CallContext) mcp.Meta {
	meta := mcp.Meta{}
	if ctx.CaptureID != "" {
		meta[metaCaptureID] = ctx.CaptureID
	}

	if ctx.CallID != "" {
		meta[metaCallID] = ctx.CallID
	}

	meta[metaApproved] = ctx.Approved
	if ctx.Trust != "" {
		meta[metaTrust] = string(ctx.Trust)
	}

	if len(ctx.URLs) > 0 {
		urls := make([]any, len(ctx.URLs))
		for i, u := range ctx.URLs {
			urls[i] = u
		}

		meta[metaURLs] = urls
	}

	return meta
}

func classifyCallError(err error) FailureKind {
	if err == nil {
		return ""
	}

	if neverSent(err) {
		return FailureNeverSent
	}

	return FailureUnknown
}

func neverSent(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, ErrServerDown) {
		return true
	}

	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}

	if errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}

	msg := strings.ToLower(err.Error())

	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "network is unreachable")
}

type bearerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (b bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)

	base := b.base
	if base == nil {
		base = http.DefaultTransport
	}

	return base.RoundTrip(clone)
}

// Reader returns the catalogue as a Reader.
func (c *Catalogue) Reader() Reader {
	return reader{c}
}

// Executor returns the catalogue as an Executor.
func (c *Catalogue) Executor() Executor {
	return executor{c}
}

type reader struct{ c *Catalogue }

func (r reader) List() []Tool { return r.c.List() }

func (r reader) Call(ctx context.Context, call Call) (Result, error) {
	res, err := r.c.invoke(ctx, call, AccessPure)
	if err != nil {
		var callErr *CallError
		if errors.As(err, &callErr) {
			return Result{Text: callErr.Error(), Trust: TrustUntrusted, IsError: true}, nil
		}

		return Result{}, err
	}

	if res.IsError {
		return res, nil
	}

	return res, nil
}

type executor struct{ c *Catalogue }

func (e executor) Call(ctx context.Context, call Call) (Result, error) {
	res, err := e.c.invoke(ctx, call, AccessImpure)
	if err != nil {
		return Result{}, err
	}

	if res.IsError {
		return res, &CallError{Kind: FailureTool, Err: errors.New(res.Text)}
	}

	return res, nil
}
