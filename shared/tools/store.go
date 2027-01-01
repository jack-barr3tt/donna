package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/store"
)

const bearerCredential = "token"

const envCredentialPrefix = "env:"

const (
	// TransportStreamableHTTP is a remote MCP server reached with streamable HTTP.
	TransportStreamableHTTP = "streamable-http"
	// TransportSSE is a remote MCP server reached with the legacy SSE transport.
	TransportSSE = "sse"
	// TransportStdio is a local MCP server started by mcp-runner.
	TransportStdio = "stdio"
)

var (
	// ErrNotFound means no external server has that name.
	ErrNotFound = errors.New("tool server not found")
	// ErrExists means an external server with that name is already stored.
	ErrExists = errors.New("tool server already exists")
	// ErrInvalid means the server or tool classification is not valid.
	ErrInvalid = errors.New("invalid tool server")
	// ErrOAuthClient means the authorization server needs a pre-registered client ID.
	ErrOAuthClient = errors.New("oauth client ID is required")
	// ErrOAuth means MCP OAuth authorization failed.
	ErrOAuth = errors.New("oauth authorization failed")
)

var serverNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

var reservedServerNames = map[string]struct{}{
	"js":        {},
	"memory":    {},
	"followups": {},
	"catalogue": {},
}

// Store persists MCP servers and their tool classification.
type Store struct {
	db    *store.Store
	creds *Credentials
}

// ServerRecord is one stored MCP server.
type ServerRecord struct {
	Name      string
	URL       string
	Auth      string
	Trust     string
	Note      string
	Own       bool
	Template  *string
	Transport string
	Command   string
	Args      []string
	Env       map[string]string
	Tools     []ToolRecord
}

// EnvVar is one environment variable for a stdio MCP server.
type EnvVar struct {
	Name      string
	Value     string
	Secret    bool
	SecretSet bool
}

// ToolRecord is the stored classification of one tool on an external server.
type ToolRecord struct {
	Name     string
	Access   string
	Approval string
	Enabled  bool
}

// SaveServer is the writable form of an MCP server. Own is set only when Donna registers its own servers.
type SaveServer struct {
	Name         string
	URL          string
	Auth         string
	Token        string
	ClientID     string
	ClientSecret string
	Trust        string
	Note         string
	Own          bool
	Template     *string
	Transport    string
	Command      string
	Args         []string
	Env          []EnvVar
	Tools        []ToolRecord
}

// NewStore returns a store backed by pool. creds may be nil until a bearer token is stored.
func NewStore(pool *pgxpool.Pool, creds *Credentials) *Store {
	return &Store{db: store.New(pool), creds: creds}
}

// List returns every stored server, ordered by name.
func (s *Store) List(ctx context.Context) ([]ServerRecord, error) {
	rows, err := s.db.ListToolServers(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]ServerRecord, 0, len(rows))
	for _, row := range rows {
		rec := fromStoreServer(row)

		tools, err := s.listTools(ctx, rec.Name)
		if err != nil {
			return nil, err
		}

		rec.Tools = tools
		out = append(out, rec)
	}

	return out, nil
}

// Get returns one stored server. ok is false when no row exists.
func (s *Store) Get(ctx context.Context, name string) (ServerRecord, bool, error) {
	row, ok, err := s.db.GetToolServer(ctx, name)
	if err != nil || !ok {
		return ServerRecord{}, ok, err
	}

	rec := fromStoreServer(row)

	tools, err := s.listTools(ctx, name)
	if err != nil {
		return ServerRecord{}, false, err
	}

	rec.Tools = tools

	return rec, true, nil
}

// Create inserts a new server, its tools and an optional bearer token.
func (s *Store) Create(ctx context.Context, in SaveServer) (ServerRecord, error) {
	rec, err := normalizeSave(in, true)
	if err != nil {
		return ServerRecord{}, err
	}

	_, exists, err := s.Get(ctx, rec.Name)
	if err != nil {
		return ServerRecord{}, err
	}

	if exists {
		return ServerRecord{}, fmt.Errorf("%w: %s", ErrExists, rec.Name)
	}

	if err := s.write(ctx, rec, in, true); err != nil {
		return ServerRecord{}, err
	}

	got, _, err := s.Get(ctx, rec.Name)

	return got, err
}

// Update replaces a stored server. An empty token keeps the current bearer token.
func (s *Store) Update(ctx context.Context, name string, in SaveServer) (ServerRecord, error) {
	in.Name = name

	rec, err := normalizeSave(in, false)
	if err != nil {
		return ServerRecord{}, err
	}

	got, exists, err := s.Get(ctx, name)
	if err != nil {
		return ServerRecord{}, err
	}

	if !exists {
		return ServerRecord{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	rec.Own = got.Own
	if rec.Template == nil {
		rec.Template = got.Template
	}

	if err := s.write(ctx, rec, in, false); err != nil {
		return ServerRecord{}, err
	}

	got, _, err = s.Get(ctx, name)

	return got, err
}

// Delete removes a server, its tools and its credentials.
func (s *Store) Delete(ctx context.Context, name string) error {
	got, exists, err := s.Get(ctx, name)
	if err != nil {
		return err
	}

	if !exists {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	if got.Own {
		return fmt.Errorf("%w: %s is reserved", ErrInvalid, name)
	}

	n, err := s.db.DeleteToolServer(ctx, name)
	if err != nil {
		return err
	}

	if n == 0 {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	if s.creds != nil {
		if err := s.creds.DeleteServer(ctx, name); err != nil {
			return err
		}
	}

	return nil
}

// TokenSet reports whether a bearer token is stored for name.
func (s *Store) TokenSet(ctx context.Context, name string) (bool, error) {
	if s.creds == nil {
		return false, nil
	}

	_, ok, err := s.creds.Get(ctx, name, bearerCredential)

	return ok, err
}

// EnvVars returns stored stdio environment variables. Secret values are omitted.
func (s *Store) EnvVars(ctx context.Context, rec ServerRecord) ([]EnvVar, error) {
	out := make([]EnvVar, 0, len(rec.Env))
	for name, value := range rec.Env {
		out = append(out, EnvVar{Name: name, Value: value})
	}

	if s.creds == nil {
		return out, nil
	}

	secrets, err := s.listEnvSecretNames(ctx, rec.Name)
	if err != nil {
		return nil, err
	}

	for _, name := range secrets {
		out = append(out, EnvVar{Name: name, Secret: true, SecretSet: true})
	}

	return out, nil
}

// EnvMap returns the combined non-secret and secret environment for a stdio server.
func (s *Store) EnvMap(ctx context.Context, rec ServerRecord) (map[string]string, error) {
	out := make(map[string]string, len(rec.Env))
	for name, value := range rec.Env {
		out[name] = value
	}

	secrets, err := s.listEnvSecretNames(ctx, rec.Name)
	if err != nil {
		return nil, err
	}

	for _, name := range secrets {
		plain, ok, err := s.creds.Get(ctx, rec.Name, envCredential(name))
		if err != nil {
			return nil, err
		}

		if ok {
			out[name] = string(plain)
		}
	}

	return out, nil
}

func (s *Store) listEnvSecretNames(ctx context.Context, server string) ([]string, error) {
	if s.creds == nil {
		return nil, nil
	}

	names, err := s.creds.ListNames(ctx, server)
	if err != nil {
		return nil, err
	}

	var out []string

	for _, name := range names {
		if strings.HasPrefix(name, envCredentialPrefix) {
			out = append(out, strings.TrimPrefix(name, envCredentialPrefix))
		}
	}

	return out, nil
}

// BearerToken returns the stored bearer token. ok is false when none is stored.
func (s *Store) BearerToken(ctx context.Context, name string) (string, bool, error) {
	if s.creds == nil {
		return "", false, nil
	}

	plain, ok, err := s.creds.Get(ctx, name, bearerCredential)
	if err != nil || !ok {
		return "", ok, err
	}

	return string(plain), true, nil
}

// SetApproval stores the approval mode for one tool.
func (s *Store) SetApproval(ctx context.Context, server, tool, approval string) error {
	return s.db.SetToolServerToolApproval(ctx, server, tool, approval)
}

// InsertTool stores a tool when it is not already saved.
func (s *Store) InsertTool(ctx context.Context, server string, tool ToolRecord) error {
	return s.db.InsertToolServerTool(ctx, server, store.ToolServerTool{
		Name: tool.Name, Access: tool.Access, Approval: tool.Approval, Enabled: tool.Enabled,
	})
}

// DiscoverDisabled inserts a newly published tool as disabled when it is not stored yet.
func (s *Store) DiscoverDisabled(ctx context.Context, server, tool string) error {
	return s.db.DiscoverToolServerTool(ctx, server, tool)
}

func (s *Store) write(ctx context.Context, rec ServerRecord, in SaveServer, creating bool) error {
	token, clientID, clientSecret := in.Token, in.ClientID, in.ClientSecret

	err := s.db.WithTx(ctx, func(st *store.Store) error {
		row := store.ToolServer{
			Name: rec.Name, URL: rec.URL, Auth: rec.Auth, Trust: rec.Trust,
			Note: rec.Note, Own: rec.Own, Template: rec.Template,
			Transport: rec.Transport, Command: rec.Command, Args: rec.Args, Env: rec.Env,
		}

		var err error
		if creating {
			err = st.InsertToolServer(ctx, row)
		} else {
			err = st.UpdateToolServer(ctx, row)
		}

		if err != nil {
			return err
		}

		if rec.Tools != nil {
			tools := make([]store.ToolServerTool, 0, len(rec.Tools))
			for _, tool := range rec.Tools {
				tools = append(tools, store.ToolServerTool{
					Name: tool.Name, Access: tool.Access, Approval: tool.Approval, Enabled: tool.Enabled,
				})
			}

			if err := st.ReplaceToolServerTools(ctx, rec.Name, tools); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	if err := s.writeToken(ctx, rec, token, creating); err != nil {
		return err
	}

	if err := s.writeOAuthClient(ctx, rec, clientID, clientSecret); err != nil {
		return err
	}

	return s.writeEnvSecrets(ctx, rec, in.Env, creating)
}

func (s *Store) writeToken(ctx context.Context, rec ServerRecord, token string, creating bool) error {
	if rec.Auth != "bearer" {
		if s.creds != nil {
			return s.creds.Delete(ctx, rec.Name, bearerCredential)
		}

		return nil
	}

	token = strings.TrimSpace(token)
	if token == "" {
		if creating {
			return fmt.Errorf("%w: bearer token is required", ErrInvalid)
		}

		ok, err := s.TokenSet(ctx, rec.Name)
		if err != nil {
			return err
		}

		if !ok {
			return fmt.Errorf("%w: bearer token is required", ErrInvalid)
		}

		return nil
	}

	if s.creds == nil {
		return ErrNoKey
	}

	return s.creds.Put(ctx, rec.Name, bearerCredential, []byte(token))
}

func (s *Store) writeOAuthClient(ctx context.Context, rec ServerRecord, clientID, clientSecret string) error {
	if rec.Auth != "oauth" {
		if s.creds == nil {
			return nil
		}

		if err := s.creds.Delete(ctx, rec.Name, oauthClientCredential); err != nil {
			return err
		}

		return s.creds.Delete(ctx, rec.Name, oauthTokensCredential)
	}

	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)

	if clientID == "" && clientSecret == "" {
		return nil
	}

	if clientID == "" {
		existing, ok, err := s.OAuthClient(ctx, rec.Name)
		if err != nil {
			return err
		}

		if !ok || existing.ID == "" {
			return fmt.Errorf("%w: oauth client ID is required", ErrInvalid)
		}

		clientID = existing.ID
		if clientSecret == "" {
			clientSecret = existing.Secret
		}
	}

	if s.creds == nil {
		return ErrNoKey
	}

	return s.putJSON(ctx, rec.Name, oauthClientCredential, oauthClient{ID: clientID, Secret: clientSecret})
}

// OAuthClient returns the stored pre-registered or dynamically registered client.
func (s *Store) OAuthClient(ctx context.Context, name string) (oauthClient, bool, error) {
	var client oauthClient

	ok, err := s.getJSON(ctx, name, oauthClientCredential, &client)

	return client, ok, err
}

// OAuthTokens returns stored OAuth tokens. ok is false when none are stored.
func (s *Store) OAuthTokens(ctx context.Context, name string) (oauthTokens, bool, error) {
	var tokens oauthTokens

	ok, err := s.getJSON(ctx, name, oauthTokensCredential, &tokens)

	return tokens, ok, err
}

// OAuthTokenSet reports whether an access token is stored for name.
func (s *Store) OAuthTokenSet(ctx context.Context, name string) (bool, error) {
	tokens, ok, err := s.OAuthTokens(ctx, name)
	if err != nil || !ok {
		return false, err
	}

	return strings.TrimSpace(tokens.AccessToken) != "", nil
}

func (s *Store) putOAuthClient(ctx context.Context, name string, client oauthClient) error {
	return s.putJSON(ctx, name, oauthClientCredential, client)
}

func (s *Store) putOAuthTokens(ctx context.Context, name string, tokens oauthTokens) error {
	return s.putJSON(ctx, name, oauthTokensCredential, tokens)
}

func (s *Store) deleteOAuthTokens(ctx context.Context, name string) error {
	if s.creds == nil {
		return nil
	}

	return s.creds.Delete(ctx, name, oauthTokensCredential)
}

func (s *Store) putJSON(ctx context.Context, server, credName string, value any) error {
	if s.creds == nil {
		return ErrNoKey
	}

	plain, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode credential %s/%s: %w", server, credName, err)
	}

	return s.creds.Put(ctx, server, credName, plain)
}

func (s *Store) getJSON(ctx context.Context, server, credName string, dest any) (bool, error) {
	if s.creds == nil {
		return false, nil
	}

	plain, ok, err := s.creds.Get(ctx, server, credName)
	if err != nil || !ok {
		return ok, err
	}

	if err := json.Unmarshal(plain, dest); err != nil {
		return false, fmt.Errorf("decode credential %s/%s: %w", server, credName, err)
	}

	return true, nil
}

func (s *Store) listTools(ctx context.Context, server string) ([]ToolRecord, error) {
	rows, err := s.db.ListToolServerTools(ctx, server)
	if err != nil {
		return nil, err
	}

	out := make([]ToolRecord, 0, len(rows))
	for _, tool := range rows {
		out = append(out, ToolRecord{
			Name: tool.Name, Access: tool.Access, Approval: tool.Approval, Enabled: tool.Enabled,
		})
	}

	return out, nil
}

func fromStoreServer(rec store.ToolServer) ServerRecord {
	args := rec.Args
	if args == nil {
		args = []string{}
	}

	env := rec.Env
	if env == nil {
		env = map[string]string{}
	}

	transport := rec.Transport
	if transport == "" {
		transport = TransportStreamableHTTP
	}

	return ServerRecord{
		Name: rec.Name, URL: rec.URL, Auth: rec.Auth, Trust: rec.Trust,
		Note: rec.Note, Own: rec.Own, Template: rec.Template,
		Transport: transport, Command: rec.Command, Args: args, Env: env,
	}
}

func normalizeSave(in SaveServer, creating bool) (ServerRecord, error) {
	name := strings.TrimSpace(in.Name)
	if !serverNamePattern.MatchString(name) {
		return ServerRecord{}, fmt.Errorf("%w: name must be a lowercase identifier", ErrInvalid)
	}

	if _, reserved := reservedServerNames[name]; reserved && !in.Own {
		return ServerRecord{}, fmt.Errorf("%w: %s is reserved", ErrInvalid, name)
	}

	transport := strings.TrimSpace(in.Transport)
	if transport == "" {
		transport = TransportStreamableHTTP
	}

	switch transport {
	case TransportStreamableHTTP, TransportSSE, TransportStdio:
	default:
		return ServerRecord{}, fmt.Errorf("%w: transport must be streamable-http, sse or stdio", ErrInvalid)
	}

	rawURL := strings.TrimSpace(in.URL)
	command := strings.TrimSpace(in.Command)
	args := normalizeArgs(in.Args)
	env := map[string]string{}

	auth := strings.TrimSpace(in.Auth)
	if auth == "" {
		auth = "none"
	}

	if transport == TransportStdio {
		if command == "" {
			return ServerRecord{}, fmt.Errorf("%w: command is required", ErrInvalid)
		}

		if rawURL == "" {
			return ServerRecord{}, fmt.Errorf("%w: url must be an http or https URL", ErrInvalid)
		}

		auth = "none"

		for _, item := range in.Env {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				return ServerRecord{}, fmt.Errorf("%w: env name is required", ErrInvalid)
			}

			if item.Secret {
				continue
			}

			env[name] = item.Value
		}
	} else {
		command = ""
		args = []string{}
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ServerRecord{}, fmt.Errorf("%w: url must be an http or https URL", ErrInvalid)
	}

	switch auth {
	case "none", "bearer", "oauth":
	default:
		return ServerRecord{}, fmt.Errorf("%w: auth must be none, bearer or oauth", ErrInvalid)
	}

	trust := strings.TrimSpace(in.Trust)
	if trust == "" {
		trust = string(TrustUntrusted)
	}

	switch trust {
	case string(TrustTrusted), string(TrustUntrusted):
	default:
		return ServerRecord{}, fmt.Errorf("%w: trust must be trusted or untrusted", ErrInvalid)
	}

	tools, err := normalizeTools(in.Tools)
	if err != nil {
		return ServerRecord{}, err
	}

	if creating && tools == nil {
		tools = []ToolRecord{}
	}

	return ServerRecord{
		Name:      name,
		URL:       rawURL,
		Auth:      auth,
		Trust:     trust,
		Note:      strings.TrimSpace(in.Note),
		Own:       in.Own,
		Template:  in.Template,
		Transport: transport,
		Command:   command,
		Args:      args,
		Env:       env,
		Tools:     tools,
	}, nil
}

func normalizeArgs(in []string) []string {
	if in == nil {
		return []string{}
	}

	out := make([]string, 0, len(in))
	out = append(out, in...)

	return out
}

func envCredential(name string) string {
	return envCredentialPrefix + name
}

func (s *Store) writeEnvSecrets(ctx context.Context, rec ServerRecord, env []EnvVar, creating bool) error {
	if rec.Transport != TransportStdio {
		if s.creds == nil {
			return nil
		}

		names, err := s.listEnvSecretNames(ctx, rec.Name)
		if err != nil {
			return err
		}

		for _, name := range names {
			if err := s.creds.Delete(ctx, rec.Name, envCredential(name)); err != nil {
				return err
			}
		}

		return nil
	}

	if env == nil && !creating {
		return nil
	}

	keep := map[string]struct{}{}

	for _, item := range env {
		name := strings.TrimSpace(item.Name)
		if name == "" || !item.Secret {
			continue
		}

		keep[name] = struct{}{}

		value := item.Value
		if strings.TrimSpace(value) == "" {
			if creating {
				return fmt.Errorf("%w: env %s is required", ErrInvalid, name)
			}

			if s.creds == nil {
				return ErrNoKey
			}

			_, ok, err := s.creds.Get(ctx, rec.Name, envCredential(name))
			if err != nil {
				return err
			}

			if !ok {
				return fmt.Errorf("%w: env %s is required", ErrInvalid, name)
			}

			continue
		}

		if s.creds == nil {
			return ErrNoKey
		}

		if err := s.creds.Put(ctx, rec.Name, envCredential(name), []byte(value)); err != nil {
			return err
		}
	}

	if s.creds == nil {
		return nil
	}

	existing, err := s.listEnvSecretNames(ctx, rec.Name)
	if err != nil {
		return err
	}

	for _, name := range existing {
		if _, ok := keep[name]; ok {
			continue
		}

		if err := s.creds.Delete(ctx, rec.Name, envCredential(name)); err != nil {
			return err
		}
	}

	return nil
}

func normalizeTools(in []ToolRecord) ([]ToolRecord, error) {
	if in == nil {
		return nil, nil
	}

	seen := make(map[string]struct{}, len(in))
	out := make([]ToolRecord, 0, len(in))

	for _, tool := range in {
		name := strings.TrimSpace(tool.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: tool name is required", ErrInvalid)
		}

		if _, dup := seen[name]; dup {
			return nil, fmt.Errorf("%w: duplicate tool %s", ErrInvalid, name)
		}

		seen[name] = struct{}{}

		access := strings.TrimSpace(tool.Access)
		if access == "" {
			access = string(AccessImpure)
		}

		switch access {
		case string(AccessPure), string(AccessImpure):
		default:
			return nil, fmt.Errorf("%w: tool %s access must be pure or impure", ErrInvalid, name)
		}

		approval := strings.TrimSpace(tool.Approval)
		if approval == "" {
			approval = "manual"
		}

		switch approval {
		case "auto", "manual":
		default:
			return nil, fmt.Errorf("%w: tool %s approval must be auto or manual", ErrInvalid, name)
		}

		out = append(out, ToolRecord{
			Name:     name,
			Access:   access,
			Approval: approval,
			Enabled:  tool.Enabled,
		})
	}

	return out, nil
}
