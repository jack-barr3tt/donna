// Package mcprunner starts local stdio MCP servers and proxies them over streamable HTTP.
package mcprunner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jack-barr3tt/donna/shared/tools"
)

const (
	defaultPoll     = 2 * time.Second
	defaultTimeout  = 30 * time.Second
	probeTTL        = 2 * time.Minute
	proxyServerName = "donna-mcp-runner"
)

// Options configures a Service.
type Options struct {
	Store   *tools.Store
	Allow   []string
	Poll    time.Duration
	Timeout time.Duration
}

// Service runs one child process per saved stdio server.
type Service struct {
	opt Options

	mu       sync.Mutex
	children map[string]*child
	probes   map[string]*child
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

type child struct {
	name    string
	key     string
	session *mcp.ClientSession
	handler http.Handler
	cancel  context.CancelFunc
	dead    chan struct{}
}

type probeRequest struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type probeResponse struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// New returns an mcp-runner. Call Start to load saved servers.
func New(opt Options) *Service {
	if opt.Poll <= 0 {
		opt.Poll = defaultPoll
	}

	if opt.Timeout <= 0 {
		opt.Timeout = defaultTimeout
	}

	if len(opt.Allow) == 0 {
		opt.Allow = []string{"npx", "uvx"}
	}

	return &Service{
		opt:      opt,
		children: make(map[string]*child),
		probes:   make(map[string]*child),
	}
}

// Start loads saved stdio servers and watches the store for changes.
func (s *Service) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	if err := s.sync(runCtx); err != nil {
		cancel()
		return err
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()

		s.watch(runCtx)
	}()

	return nil
}

// Close stops every child process.
func (s *Service) Close() {
	if s.cancel != nil {
		s.cancel()
	}

	s.wg.Wait()

	s.mu.Lock()
	defer s.mu.Unlock()

	for name, item := range s.children {
		s.stopLocked(name, item)
	}

	for id, item := range s.probes {
		item.close()
		delete(s.probes, id)
	}
}

// Handler serves health, temporary probe MCP endpoints and saved stdio servers.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/probe", s.serveProbe)
	mux.HandleFunc("/probes/", s.serveProbeMCP)
	mux.HandleFunc("/servers/", s.serveMCP)

	return mux
}

func (s *Service) watch(ctx context.Context) {
	ticker := time.NewTicker(s.opt.Poll)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.sync(ctx); err != nil {
				slog.Error("sync stdio servers", "err", err)
			}

			s.restartDead()

			if err := s.sync(ctx); err != nil {
				slog.Error("sync stdio servers", "err", err)
			}
		}
	}
}

func (s *Service) sync(ctx context.Context) error {
	if s.opt.Store == nil {
		return nil
	}

	listed, err := s.opt.Store.List(ctx)
	if err != nil {
		return fmt.Errorf("list tool servers: %w", err)
	}

	want := make(map[string]tools.ServerRecord)

	for _, rec := range listed {
		if rec.Own || rec.Transport != tools.TransportStdio {
			continue
		}

		want[rec.Name] = rec
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for name, item := range s.children {
		rec, ok := want[name]
		if !ok {
			s.stopLocked(name, item)
			continue
		}

		key, keyErr := s.recordKey(ctx, rec)
		if keyErr != nil {
			slog.Error("stdio server env", "server", name, "err", keyErr)
			continue
		}

		if item.key != key {
			s.stopLocked(name, item)
		}
	}

	for name, rec := range want {
		if _, ok := s.children[name]; ok {
			continue
		}

		if err := s.startLocked(ctx, rec); err != nil {
			slog.Error("start stdio server", "server", name, "err", err)
		}
	}

	return nil
}

func (s *Service) restartDead() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for name, item := range s.children {
		select {
		case <-item.dead:
			slog.Info("stdio server exited", "server", name)
			s.stopLocked(name, item)
		default:
		}
	}
}

func (s *Service) startLocked(ctx context.Context, rec tools.ServerRecord) error {
	env, err := s.opt.Store.EnvMap(ctx, rec)
	if err != nil {
		return err
	}

	started, err := s.launch(ctx, rec.Command, rec.Args, env)
	if err != nil {
		return err
	}

	key, err := s.recordKey(ctx, rec)
	if err != nil {
		started.close()
		return err
	}

	started.name = rec.Name
	started.key = key
	s.children[rec.Name] = started

	return nil
}

func (s *Service) stopLocked(name string, item *child) {
	item.close()
	delete(s.children, name)
}

func (s *Service) recordKey(ctx context.Context, rec tools.ServerRecord) (string, error) {
	env, err := s.opt.Store.EnvMap(ctx, rec)
	if err != nil {
		return "", err
	}

	body, err := json.Marshal(struct {
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
	}{Command: rec.Command, Args: rec.Args, Env: env})
	if err != nil {
		return "", fmt.Errorf("encode server: %w", err)
	}

	return string(body), nil
}

func (s *Service) launch(ctx context.Context, command string, args []string, env map[string]string) (*child, error) {
	command = strings.TrimSpace(command)
	if !s.allowed(command) {
		return nil, fmt.Errorf("command must be npx or uvx")
	}

	runCtx, cancel := context.WithCancel(ctx)
	cmd := exec.Command(command, args...)
	cmd.Env = mergeEnv(os.Environ(), env)
	cmd.Stderr = os.Stderr

	client := mcp.NewClient(&mcp.Implementation{Name: proxyServerName, Version: "v0.0.1"}, nil)

	session, err := client.Connect(runCtx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("start %s: %w", command, err)
	}

	proxy, err := proxyServer(session)
	if err != nil {
		_ = session.Close()

		cancel()

		return nil, err
	}

	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return proxy
	}, nil)

	dead := make(chan struct{})

	go func() {
		_ = session.Wait()

		close(dead)
	}()

	return &child{session: session, handler: handler, cancel: cancel, dead: dead}, nil
}

func (s *Service) startProbe(command string, args []string, env map[string]string) (string, *child, error) {
	started, err := s.launch(context.Background(), command, args, env)
	if err != nil {
		return "", nil, err
	}

	id, err := probeID()
	if err != nil {
		started.close()
		return "", nil, err
	}

	s.mu.Lock()
	s.probes[id] = started
	s.mu.Unlock()

	time.AfterFunc(probeTTL, func() {
		s.stopProbe(id)
	})

	return id, started, nil
}

func (s *Service) stopProbe(id string) {
	s.mu.Lock()
	item := s.probes[id]
	delete(s.probes, id)
	s.mu.Unlock()

	if item != nil {
		item.close()
	}
}

func probeID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("probe id: %w", err)
	}

	return hex.EncodeToString(buf[:]), nil
}

func (s *Service) allowed(command string) bool {
	for _, item := range s.opt.Allow {
		if command == item {
			return true
		}
	}

	return false
}

func (c *child) close() {
	if c.session != nil {
		_ = c.session.Close()
	}

	if c.cancel != nil {
		c.cancel()
	}
}

func mergeEnv(base []string, extra map[string]string) []string {
	out := append([]string{}, base...)

	for name, value := range extra {
		prefix := name + "="
		replaced := false

		for i, item := range out {
			if strings.HasPrefix(item, prefix) {
				out[i] = prefix + value
				replaced = true

				break
			}
		}

		if !replaced {
			out = append(out, prefix+value)
		}
	}

	return out
}

func proxyServer(session *mcp.ClientSession) (*mcp.Server, error) {
	srv := mcp.NewServer(&mcp.Implementation{Name: proxyServerName, Version: "v0.0.1"}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, fmt.Errorf("list tools: %w", err)
		}

		copied := *tool
		if copied.InputSchema == nil {
			copied.InputSchema = json.RawMessage(`{"type":"object"}`)
		}

		srv.AddTool(&copied, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return session.CallTool(ctx, &mcp.CallToolParams{
				Name:      req.Params.Name,
				Arguments: req.Params.Arguments,
				Meta:      req.Params.Meta,
			})
		})
	}

	return srv, nil
}
