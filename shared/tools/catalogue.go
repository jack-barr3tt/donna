package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultCallTimeout     = 30 * time.Second
	defaultReconnectEvery  = 2 * time.Second
	defaultPingTimeout     = 2 * time.Second
	defaultResultMaxTokens = 2000
	metaThreadID           = "donna/thread_id"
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

// OwnHTTPServer is one of Donna's MCP servers reached over streamable HTTP.
type OwnHTTPServer struct {
	Name  string
	URL   string
	Trust string
	Note  string
	Tools map[string]Allow
}

// Options configures a Catalogue.
type Options struct {
	Store           *Store
	Files           Files
	PublicURL       string
	ResultMaxTokens int
	CallTimeout     time.Duration
	ReconnectEvery  time.Duration
	PingTimeout     time.Duration
	MCPRunnerURL    string
}

// Catalogue connects to MCP servers, keeps the allow-list, and implements
// Reader and Executor.
type Catalogue struct {
	opt Options

	mu      sync.Mutex
	servers map[string]*server
	closed  bool
	started bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	oauthMu      sync.Mutex
	oauthPending map[string]oauthPending
}

type server struct {
	name      string
	own       bool
	trust     Trust
	note      string
	allow     map[string]classified
	transport string
	url       string
	authType  string
	template  string
	command   string
	args      []string
	env       []EnvVar

	mu        sync.Mutex
	sessionMu sync.RWMutex
	session   *mcp.ClientSession
	healthy   bool
	err       string
	tools     map[string]listedTool
	files     filesSettings
}

type classified struct {
	access         Access
	approval       string
	approvalSource string
	enabled        bool
}

type listedTool struct {
	name        string
	description string
	schema      json.RawMessage
	modelSchema json.RawMessage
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

	return &Catalogue{
		opt:          opt,
		servers:      make(map[string]*server),
		oauthPending: make(map[string]oauthPending),
	}
}

func classifyOwn(tools map[string]Allow) map[string]classified {
	out := make(map[string]classified, len(tools))
	for name, allow := range tools {
		c := classify(allow.Access, allow.Approval, true)
		c.enabled = true
		out[name] = c
	}

	return out
}

func ownToolRecords(tools map[string]Allow) []ToolRecord {
	out := make([]ToolRecord, 0, len(tools))
	for name, allow := range tools {
		approval := allow.Approval
		if approval != "auto" && approval != "manual" {
			approval = "manual"
		}

		out = append(out, ToolRecord{
			Name: name, Access: allow.Access, Approval: approval, Enabled: true,
		})
	}

	return out
}

func applyStoredApproval(allow map[string]classified, stored []ToolRecord) {
	for _, tool := range stored {
		class, ok := allow[tool.Name]
		if !ok || class.access != AccessImpure {
			continue
		}

		if tool.Approval == "auto" || tool.Approval == "manual" {
			class.approval = tool.Approval
			class.approvalSource = "stored"
			allow[tool.Name] = class
		}
	}
}

func persistOwn(store *Store, own OwnHTTPServer, trust Trust) ([]ToolRecord, error) {
	ctx := context.Background()
	in := SaveServer{
		Name:      own.Name,
		URL:       own.URL,
		Auth:      "none",
		Trust:     string(trust),
		Note:      own.Note,
		Own:       true,
		Transport: TransportStreamableHTTP,
		Tools:     ownToolRecords(own.Tools),
	}

	rec, exists, err := store.Get(ctx, own.Name)
	if err != nil {
		return nil, err
	}

	if !exists {
		created, err := store.Create(ctx, in)
		if err == nil {
			return created.Tools, nil
		}

		if !errors.Is(err, ErrExists) {
			return nil, err
		}

		rec, exists, err = store.Get(ctx, own.Name)
		if err != nil {
			return nil, err
		}

		if !exists {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, own.Name)
		}
	}

	if rec.URL != own.URL || rec.Auth != "none" || rec.Trust != string(trust) || rec.Note != own.Note {
		in.Tools = nil
		if _, err := store.Update(ctx, own.Name, in); err != nil {
			return nil, err
		}
	}

	have := make(map[string]struct{}, len(rec.Tools))
	for _, tool := range rec.Tools {
		have[tool.Name] = struct{}{}
	}

	for _, tool := range ownToolRecords(own.Tools) {
		if _, ok := have[tool.Name]; ok {
			continue
		}

		if err := store.InsertTool(ctx, own.Name, tool); err != nil {
			return nil, err
		}
	}

	got, _, err := store.Get(ctx, own.Name)
	if err != nil {
		return nil, err
	}

	return got.Tools, nil
}

func classifyStored(tools []ToolRecord) map[string]classified {
	out := make(map[string]classified, len(tools))
	for _, tool := range tools {
		c := classify(tool.Access, tool.Approval, false)
		c.enabled = tool.Enabled
		out[tool.Name] = c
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
			c.approvalSource = "stored"
		}
	} else if own {
		c.approvalSource = "code"
	}

	return c
}

func (c *Catalogue) externalFromRecord(rec ServerRecord) *server {
	trust := TrustUntrusted
	if rec.Trust == string(TrustTrusted) {
		trust = TrustTrusted
	}

	transport := rec.Transport
	if transport == "" {
		transport = TransportStreamableHTTP
	}

	s := &server{
		name:      rec.Name,
		trust:     trust,
		note:      rec.Note,
		allow:     classifyStored(rec.Tools),
		transport: transport,
		url:       rec.URL,
		authType:  rec.Auth,
		command:   rec.Command,
		args:      rec.Args,
		tools:     make(map[string]listedTool),
	}
	if rec.Template != nil {
		s.template = *rec.Template
	}

	return s
}

// RegisterHTTP adds one of Donna's streamable HTTP servers. Call before or after Start.
func (c *Catalogue) RegisterHTTP(own OwnHTTPServer) error {
	if strings.TrimSpace(own.Name) == "" {
		return fmt.Errorf("own server name is required")
	}

	if strings.TrimSpace(own.URL) == "" {
		return fmt.Errorf("own server %s has no URL", own.Name)
	}

	trust := TrustTrusted
	if own.Trust == string(TrustUntrusted) {
		trust = TrustUntrusted
	}

	c.mu.Lock()

	if _, exists := c.servers[own.Name]; exists {
		c.mu.Unlock()
		return fmt.Errorf("tool server %s is already registered", own.Name)
	}

	allow := classifyOwn(own.Tools)
	if c.opt.Store != nil {
		stored, err := persistOwn(c.opt.Store, own, trust)
		if err != nil {
			c.mu.Unlock()
			return err
		}

		applyStoredApproval(allow, stored)
	}

	s := &server{
		name:      own.Name,
		own:       true,
		trust:     trust,
		note:      own.Note,
		allow:     allow,
		transport: TransportStreamableHTTP,
		url:       own.URL,
		tools:     make(map[string]listedTool),
	}
	c.servers[own.Name] = s

	started := c.started && !c.closed
	c.mu.Unlock()

	if started {
		c.connect(context.Background(), s)
	}

	return nil
}

// Start loads external servers, connects to every server and begins health checks.
func (c *Catalogue) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return fmt.Errorf("catalogue is closed")
	}

	if err := c.loadExternalLocked(ctx); err != nil {
		c.mu.Unlock()
		return err
	}

	runCtx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.started = true
	servers := c.snapshotServers()
	c.mu.Unlock()

	for _, s := range servers {
		c.connect(ctx, s)
	}

	c.wg.Add(1)
	go c.watch(runCtx)

	return nil
}

// syncFromStore reloads external servers when Settings changed them in another process.
func (c *Catalogue) syncFromStore(ctx context.Context) {
	if c.opt.Store == nil {
		return
	}

	records, err := c.opt.Store.List(ctx)
	if err != nil {
		slog.Warn("load tool servers", "err", err)
		return
	}

	if !c.externalStoreChanged(records) {
		return
	}

	if err := c.Reload(ctx); err != nil {
		slog.Warn("reload tool servers", "err", err)
	}
}

func (c *Catalogue) externalStoreChanged(records []ServerRecord) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	want := make(map[string]ServerRecord, len(records))
	for _, rec := range records {
		if rec.Own {
			continue
		}

		want[rec.Name] = rec
	}

	got := 0

	for name, s := range c.servers {
		if s.own {
			continue
		}

		got++

		rec, ok := want[name]
		if !ok {
			return true
		}

		if s.url != rec.URL || s.authType != rec.Auth || string(s.trust) != rec.Trust || s.note != rec.Note {
			return true
		}

		if !sameAllow(s.allow, rec.Tools) {
			return true
		}
	}

	return got != len(want)
}

func sameAllow(allow map[string]classified, tools []ToolRecord) bool {
	want := classifyStored(tools)
	if len(allow) != len(want) {
		return false
	}

	for name, class := range want {
		got, ok := allow[name]
		if !ok || got != class {
			return false
		}
	}

	return true
}

// Reload reconnects external servers from the store. Own servers stay as they are.
func (c *Catalogue) Reload(ctx context.Context) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return fmt.Errorf("catalogue is closed")
	}

	if err := c.loadExternalLocked(ctx); err != nil {
		c.mu.Unlock()
		return err
	}

	started := c.started
	servers := c.snapshotServers()
	c.mu.Unlock()

	if !started {
		return nil
	}

	for _, s := range servers {
		if s.own {
			continue
		}

		c.connect(ctx, s)
	}

	return nil
}

func (c *Catalogue) loadExternalLocked(ctx context.Context) error {
	if c.opt.Store == nil {
		return nil
	}

	records, err := c.opt.Store.List(ctx)
	if err != nil {
		return err
	}

	keep := make(map[string]struct{}, len(records))

	for _, rec := range records {
		if rec.Own {
			continue
		}

		keep[rec.Name] = struct{}{}
		if existing, ok := c.servers[rec.Name]; ok {
			if existing.own {
				return fmt.Errorf("tool server %s conflicts with one of Donna's servers", rec.Name)
			}

			if err := existing.closeSession(); err != nil {
				slog.Warn("close tool server session", "server", existing.name, "err", err)
			}
		}

		c.servers[rec.Name] = c.externalFromRecord(rec)
	}

	for name, s := range c.servers {
		if s.own {
			continue
		}

		if _, ok := keep[name]; ok {
			continue
		}

		if err := s.closeSession(); err != nil {
			slog.Warn("close tool server session", "server", s.name, "err", err)
		}

		delete(c.servers, name)
	}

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
			c.syncFromStore(ctx)

			c.mu.Lock()
			servers := c.snapshotServers()
			c.mu.Unlock()

			for _, s := range servers {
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
	s.files = filesSettingsFromSession(session)
	s.mu.Unlock()
}

func filesSettingsFromSession(session *mcp.ClientSession) filesSettings {
	if session == nil {
		return filesSettings{}
	}

	res := session.InitializeResult()
	if res == nil || res.Capabilities == nil || res.Capabilities.Extensions == nil {
		return filesSettings{}
	}

	raw, ok := res.Capabilities.Extensions[filesExtension]
	if !ok {
		return filesSettings{}
	}

	return parseFilesSettings(raw)
}

func mcpClient() *mcp.Client {
	caps := &mcp.ClientCapabilities{}
	caps.AddExtension(filesExtension, map[string]any{
		"upload":   map[string]any{},
		"download": map[string]any{},
	})

	caps.Elicitation = &mcp.ElicitationCapabilities{
		Form: &mcp.FormElicitationCapabilities{},
	}

	return mcp.NewClient(&mcp.Implementation{Name: "donna", Version: "v0.0.1"}, &mcp.ClientOptions{
		Capabilities:       caps,
		ElicitationHandler: handleElicit,
		MultiRoundTrip:     &mcp.MultiRoundTripOptions{Disabled: true},
	})
}

func (c *Catalogue) dial(ctx context.Context, s *server) (*mcp.ClientSession, map[string]listedTool, error) {
	transport, err := c.transport(ctx, s, "")
	if err != nil {
		return nil, nil, err
	}

	client := mcpClient()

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

func (c *Catalogue) transport(ctx context.Context, s *server, tokenOverride string) (mcp.Transport, error) {
	switch s.transport {
	case "", "http", TransportStreamableHTTP, TransportStdio:
		httpClient, err := c.mcpHTTPClient(ctx, s, tokenOverride)
		if err != nil {
			return nil, err
		}

		return &mcp.StreamableClientTransport{
			Endpoint:             s.url,
			HTTPClient:           httpClient,
			MaxRetries:           -1,
			DisableStandaloneSSE: true,
		}, nil
	case TransportSSE:
		httpClient, err := c.mcpHTTPClient(ctx, s, tokenOverride)
		if err != nil {
			return nil, err
		}

		return &mcp.SSEClientTransport{
			Endpoint:   s.url,
			HTTPClient: httpClient,
		}, nil
	default:
		return nil, fmt.Errorf("unknown transport %q", s.transport)
	}
}

func (c *Catalogue) mcpHTTPClient(ctx context.Context, s *server, tokenOverride string) (*http.Client, error) {
	httpClient := &http.Client{Timeout: c.opt.CallTimeout}
	token := strings.TrimSpace(tokenOverride)

	if s.authType == "oauth" {
		if _, err := c.oauthAccessToken(ctx, s.name); err != nil {
			return nil, err
		}

		httpClient.Transport = &oauthRoundTripper{cat: c, server: s.name, base: http.DefaultTransport}

		return httpClient, nil
	}

	if s.authType == "bearer" && token == "" {
		if c.opt.Store == nil {
			return nil, fmt.Errorf("bearer token is not stored")
		}

		stored, ok, err := c.opt.Store.BearerToken(ctx, s.name)
		if err != nil {
			return nil, err
		}

		if !ok || strings.TrimSpace(stored) == "" {
			return nil, fmt.Errorf("bearer token is not stored")
		}

		token = stored
	}

	if token != "" {
		httpClient.Transport = bearerRoundTripper{token: token, base: http.DefaultTransport}
	}

	return httpClient, nil
}

// MCPRunnerMCPURL is the streamable HTTP endpoint mcp-runner serves for a stdio server.
func MCPRunnerMCPURL(base, name string) string {
	return strings.TrimRight(strings.TrimSpace(base), "/") + "/servers/" + name + "/mcp"
}

func (c *Catalogue) loadTools(ctx context.Context, s *server, session *mcp.ClientSession) (map[string]listedTool, error) {
	found := make(map[string]*mcp.Tool)

	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, fmt.Errorf("list tools: %w", err)
		}

		found[tool.Name] = tool
	}

	if !s.own && c.opt.Store != nil {
		if err := c.discoverNewTools(ctx, s, found); err != nil {
			return nil, err
		}
	}

	s.mu.Lock()
	allow := s.allow
	s.mu.Unlock()

	listed := make(map[string]listedTool)

	var missing []string

	for name, class := range allow {
		if !class.enabled {
			continue
		}

		tool, ok := found[name]
		if !ok {
			missing = append(missing, name)
			continue
		}

		item, err := listedFromMCP(s, name, class, tool)
		if err != nil {
			return nil, err
		}

		listed[name] = item
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("server is missing listed tools: %s", strings.Join(missing, ", "))
	}

	return listed, nil
}

func (c *Catalogue) discoverNewTools(ctx context.Context, s *server, found map[string]*mcp.Tool) error {
	s.mu.Lock()
	allow := s.allow
	s.mu.Unlock()

	changed := false

	for name := range found {
		if _, ok := allow[name]; ok {
			continue
		}

		if err := c.opt.Store.DiscoverDisabled(ctx, s.name, name); err != nil {
			return err
		}

		changed = true
	}

	if !changed {
		return nil
	}

	rec, ok, err := c.opt.Store.Get(ctx, s.name)
	if err != nil {
		return err
	}

	if !ok {
		return nil
	}

	s.mu.Lock()
	s.allow = classifyStored(rec.Tools)
	s.mu.Unlock()

	return nil
}

func listedFromMCP(s *server, name string, class classified, tool *mcp.Tool) (listedTool, error) {
	schema, err := json.Marshal(tool.InputSchema)
	if err != nil {
		return listedTool{}, fmt.Errorf("schema for %s: %w", name, err)
	}

	if class.access == AccessPure && destructiveHint(tool) {
		slog.Warn("tool marked pure is hinted as destructive", "server", s.name, "tool", name)
	}

	return listedTool{
		name:        tool.Name,
		description: tool.Description,
		schema:      schema,
		modelSchema: rewriteFileSchema(schema),
		classified:  class,
	}, nil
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
	s.files = filesSettings{}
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
// The result is sorted by server name, then tool name, so the agent prompt prefix stays stable.
func (c *Catalogue) List() []Tool {
	c.syncFromStore(context.Background())

	c.mu.Lock()
	servers := c.snapshotServers()
	c.mu.Unlock()

	var out []Tool

	for _, s := range servers {
		s.mu.Lock()
		if s.healthy {
			for _, tool := range s.tools {
				schema := tool.modelSchema
				if len(schema) == 0 {
					schema = tool.schema
				}

				out = append(out, Tool{
					Server:      s.name,
					Name:        tool.name,
					Description: tool.description,
					InputSchema: append(json.RawMessage(nil), schema...),
					Access:      tool.classified.access,
					Approval:    tool.classified.approval,
					Trust:       s.trust,
					Note:        s.note,
				})
			}
		}
		s.mu.Unlock()
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Server != out[j].Server {
			return out[i].Server < out[j].Server
		}

		return out[i].Name < out[j].Name
	})

	return out
}

// Ready returns ErrUnavailable when any configured or registered server is not healthy.
func (c *Catalogue) Ready() error {
	var down []string

	for _, st := range c.Status() {
		if !st.Healthy {
			down = append(down, st.Name)
		}
	}

	if len(down) == 0 {
		return nil
	}

	sort.Strings(down)

	return fmt.Errorf("%w: %s", ErrUnavailable, strings.Join(down, ", "))
}

// Status returns every configured or registered server, including unhealthy ones.
func (c *Catalogue) Status() []ServerStatus {
	c.syncFromStore(context.Background())

	c.mu.Lock()
	servers := c.snapshotServers()
	c.mu.Unlock()

	out := make([]ServerStatus, 0, len(servers))
	for _, s := range servers {
		s.mu.Lock()

		st := ServerStatus{
			Name:      s.name,
			Healthy:   s.healthy,
			Error:     s.err,
			Trust:     s.trust,
			Note:      s.note,
			Own:       s.own,
			URL:       s.url,
			Auth:      s.authType,
			Template:  s.template,
			Transport: s.transport,
			Command:   s.command,
			Args:      s.args,
			Env:       s.env,
		}
		for name, class := range s.allow {
			item := ToolStatus{
				Name:           name,
				Access:         class.access,
				Approval:       class.approval,
				ApprovalSource: class.approvalSource,
				Enabled:        class.enabled,
			}

			if tool, ok := s.tools[name]; ok {
				item.Description = tool.description
			}

			st.Tools = append(st.Tools, item)
		}
		s.mu.Unlock()

		if !s.own && c.opt.Store != nil && st.Transport == TransportStdio {
			rec, ok, err := c.opt.Store.Get(context.Background(), s.name)
			if err != nil {
				slog.Warn("load tool server env", "server", s.name, "err", err)
			} else if ok {
				env, err := c.opt.Store.EnvVars(context.Background(), rec)
				if err != nil {
					slog.Warn("load tool server env", "server", s.name, "err", err)
				} else {
					st.Env = env
				}
			}
		}

		if !s.own && c.opt.Store != nil {
			switch s.authType {
			case "bearer":
				ok, err := c.opt.Store.TokenSet(context.Background(), s.name)
				if err != nil {
					slog.Warn("load tool server token flag", "server", s.name, "err", err)
				} else {
					st.TokenSet = ok
				}
			case "oauth":
				ok, err := c.opt.Store.OAuthTokenSet(context.Background(), s.name)
				if err != nil {
					slog.Warn("load tool server oauth flag", "server", s.name, "err", err)
				} else {
					st.TokenSet = ok
				}
			}
		}

		out = append(out, st)
	}

	return out
}

// DefaultApproval returns the stored or code approval for an impure tool, without a user override.
func (c *Catalogue) DefaultApproval(server, tool string) (string, bool) {
	c.mu.Lock()
	s, ok := c.servers[server]
	c.mu.Unlock()

	if !ok {
		return "", false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	class, ok := s.allow[tool]
	if !ok || class.access != AccessImpure {
		return "", false
	}

	if class.approval == "" {
		return "manual", true
	}

	return class.approval, true
}

// LookupTool reports whether a listed tool exists and its access.
func (c *Catalogue) LookupTool(server, tool string) (Access, bool) {
	c.mu.Lock()
	s, ok := c.servers[server]
	c.mu.Unlock()

	if !ok {
		return "", false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	class, ok := s.allow[tool]
	if !ok {
		return "", false
	}

	return class.access, true
}

// SetRule stores the approval mode for an impure tool.
func (c *Catalogue) SetRule(ctx context.Context, server, tool, mode string) error {
	if mode != "auto" && mode != "manual" {
		return fmt.Errorf("%w: mode must be auto or manual", ErrInvalid)
	}

	c.mu.Lock()
	s, ok := c.servers[server]
	c.mu.Unlock()

	if !ok {
		return fmt.Errorf("%w: unknown tool %s/%s", ErrInvalid, server, tool)
	}

	s.mu.Lock()
	class, found := s.allow[tool]
	s.mu.Unlock()

	if !found {
		return fmt.Errorf("%w: unknown tool %s/%s", ErrInvalid, server, tool)
	}

	if class.access != AccessImpure {
		return fmt.Errorf("%w: %s/%s is pure", ErrInvalid, server, tool)
	}

	if c.opt.Store == nil {
		return fmt.Errorf("%w: tool store is not configured", ErrInvalid)
	}

	if err := c.opt.Store.SetApproval(ctx, server, tool, mode); err != nil {
		return err
	}

	s.mu.Lock()
	class.approval = mode
	class.approvalSource = "stored"
	s.allow[tool] = class
	s.mu.Unlock()

	return nil
}

// Call runs a tool. Prefer Reader.Call, which refuses impure tools, and Executor.Call.
func (c *Catalogue) Call(ctx context.Context, call Call) (Result, error) {
	return c.invoke(ctx, call, "")
}

func (c *Catalogue) invoke(ctx context.Context, call Call, want Access) (Result, error) {
	c.syncFromStore(ctx)

	s, tool, err := c.lookup(call.Server, call.Tool)
	if err != nil {
		return Result{}, err
	}

	if want == AccessPure && tool.classified.access != AccessPure {
		return Result{}, fmt.Errorf("%w: %s/%s", ErrImpure, call.Server, call.Tool)
	}

	s.mu.Lock()
	session := s.session
	healthy := s.healthy
	own := s.own
	trust := s.trust
	schema := tool.schema
	files := s.files
	s.mu.Unlock()

	if !healthy || session == nil {
		return Result{}, &CallError{Kind: FailureNeverSent, Err: ErrServerDown}
	}

	args, err := decodeArgs(call.Arguments)
	if err != nil {
		return Result{}, &CallError{Kind: FailureNeverSent, Err: err}
	}

	resolved, err := c.resolveCallFiles(ctx, files, schema, args, call.Context.ThreadID)
	if err != nil {
		return Result{Text: err.Error(), Trust: TrustUntrusted, IsError: true}, nil
	}

	args = resolved.args

	params := &mcp.CallToolParams{Name: call.Tool, Arguments: args}
	if own {
		params.Meta = callMeta(call.Context)
	}

	callCtx, cancel := context.WithTimeout(ctx, c.opt.CallTimeout)
	defer cancel()

	res, err := c.callTool(callCtx, s, session, params)
	if err != nil {
		kind := classifyCallError(err)
		if kind == FailureUnknown || kind == FailureNeverSent {
			s.markDown(err.Error())
			_ = s.closeSession()
		}

		return Result{}, &CallError{Kind: kind, Err: err}
	}

	secrets := fileSecrets(resolved.bindings, nil)

	for round := 0; res != nil && res.NeedsInput(); round++ {
		if round >= maxElicitationRounds {
			return Result{Text: "the tool asked for too many confirmations", Trust: Trust(trust), IsError: true}, nil
		}

		pending, elicitErr := elicitationFromResult(res)
		if elicitErr != nil {
			return Result{Text: elicitErr.Error(), Trust: Trust(trust), IsError: true}, nil
		}

		if pending != nil {
			resume, allowErr := allowOnceResume(*pending)
			if allowErr != nil {
				return Result{Text: allowErr.Error(), Trust: Trust(trust), IsError: true}, nil
			}

			if err := applyResume(params, resume); err != nil {
				return Result{Text: err.Error(), Trust: Trust(trust), IsError: true}, nil
			}

			retried, retryErr := c.callTool(callCtx, s, session, params)
			if retryErr != nil {
				kind := classifyCallError(retryErr)
				if kind == FailureUnknown || kind == FailureNeverSent {
					s.markDown(retryErr.Error())
					_ = s.closeSession()
				}

				return Result{}, &CallError{Kind: kind, Err: retryErr}
			}

			res = retried

			continue
		}

		retried, uploadSecrets, uploadErr := c.finishFileUpload(callCtx, s, session, params, resolved, res)
		if uploadErr != nil {
			var callErr *CallError
			if errors.As(uploadErr, &callErr) {
				return Result{}, callErr
			}

			return Result{Text: uploadErr.Error(), Trust: Trust(trust), IsError: true}, nil
		}

		res = retried

		secrets = append(secrets, uploadSecrets...)
	}

	text := cutTokens(redactFileResult(resultText(res), secrets), c.opt.ResultMaxTokens)

	out := Result{
		Text:    text,
		Trust:   Trust(resultTrust(string(trust), own, res)),
		IsError: res != nil && res.IsError,
	}

	return out, nil
}

func (c *Catalogue) callTool(ctx context.Context, s *server, session *mcp.ClientSession, params *mcp.CallToolParams) (*mcp.CallToolResult, error) {
	s.sessionMu.RLock()
	defer s.sessionMu.RUnlock()

	return session.CallTool(ctx, params)
}

func (c *Catalogue) finishFileUpload(ctx context.Context, s *server, session *mcp.ClientSession, params *mcp.CallToolParams, resolved resolvedFiles, res *mcp.CallToolResult) (*mcp.CallToolResult, []string, error) {
	if len(res.InputRequests) > 0 {
		return nil, nil, fmt.Errorf("the tool asked for more input that Donna cannot provide")
	}

	if strings.TrimSpace(res.RequestState) == "" {
		return nil, nil, fmt.Errorf("the tool asked for a file upload without continuing state")
	}

	targets, err := uploadTargets(res)
	if err != nil {
		return nil, nil, err
	}

	matched, err := matchUploadTargets(resolved.bindings, targets)
	if err != nil {
		return nil, nil, err
	}

	now := time.Now()
	for _, target := range matched {
		if expiredTarget(target, now) {
			return nil, nil, fmt.Errorf("the file upload target expired")
		}
	}

	if err := c.sendUploads(ctx, s, resolved.bindings, matched); err != nil {
		return nil, fileSecrets(resolved.bindings, matched), err
	}

	retry := *params
	retry.RequestState = res.RequestState

	retried, err := c.callTool(ctx, s, session, &retry)
	if err != nil {
		kind := classifyCallError(err)
		if kind == FailureUnknown || kind == FailureNeverSent {
			s.markDown(err.Error())
			_ = s.closeSession()
		}

		return nil, fileSecrets(resolved.bindings, matched), &CallError{Kind: kind, Err: err}
	}

	if retried != nil && retried.NeedsInput() {
		return nil, fileSecrets(resolved.bindings, matched), fmt.Errorf("the tool asked for another file upload")
	}

	return retried, fileSecrets(resolved.bindings, matched), nil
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
	if ctx.ThreadID != "" {
		meta[metaThreadID] = ctx.ThreadID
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
	res, err := e.c.invoke(ctx, call, "")
	if err != nil {
		return Result{}, err
	}

	if res.IsError {
		return res, &CallError{Kind: FailureTool, Err: errors.New(res.Text)}
	}

	return res, nil
}
