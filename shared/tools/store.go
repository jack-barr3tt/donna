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
}

// Store persists MCP servers and their tool classification.
type Store struct {
	db    *store.Store
	creds *Credentials
}

// ServerRecord is one stored MCP server.
type ServerRecord struct {
	Name     string
	URL      string
	Auth     string
	Trust    string
	Note     string
	Enabled  bool
	Own      bool
	Template *string
	Tools    []ToolRecord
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
	Enabled      *bool
	Own          bool
	Template     *string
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

	if err := s.write(ctx, rec, in.Token, in.ClientID, in.ClientSecret, true); err != nil {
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

	if err := s.write(ctx, rec, in.Token, in.ClientID, in.ClientSecret, false); err != nil {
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

func (s *Store) write(ctx context.Context, rec ServerRecord, token, clientID, clientSecret string, creating bool) error {
	err := s.db.WithTx(ctx, func(st *store.Store) error {
		row := store.ToolServer{
			Name: rec.Name, URL: rec.URL, Auth: rec.Auth, Trust: rec.Trust,
			Note: rec.Note, Enabled: rec.Enabled, Own: rec.Own, Template: rec.Template,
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

	return s.writeOAuthClient(ctx, rec, clientID, clientSecret)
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
	return ServerRecord{
		Name: rec.Name, URL: rec.URL, Auth: rec.Auth, Trust: rec.Trust,
		Note: rec.Note, Enabled: rec.Enabled, Own: rec.Own, Template: rec.Template,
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

	rawURL := strings.TrimSpace(in.URL)

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ServerRecord{}, fmt.Errorf("%w: url must be an http or https URL", ErrInvalid)
	}

	auth := strings.TrimSpace(in.Auth)
	if auth == "" {
		auth = "none"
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

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	tools, err := normalizeTools(in.Tools)
	if err != nil {
		return ServerRecord{}, err
	}

	if creating && tools == nil {
		tools = []ToolRecord{}
	}

	return ServerRecord{
		Name:     name,
		URL:      rawURL,
		Auth:     auth,
		Trust:    trust,
		Note:     strings.TrimSpace(in.Note),
		Enabled:  enabled,
		Own:      in.Own,
		Template: in.Template,
		Tools:    tools,
	}, nil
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
