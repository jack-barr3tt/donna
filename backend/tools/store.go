package tools

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const bearerCredential = "token"

var (
	// ErrNotFound means no external server has that name.
	ErrNotFound = errors.New("tool server not found")
	// ErrExists means an external server with that name is already stored.
	ErrExists = errors.New("tool server already exists")
	// ErrInvalid means the server or tool classification is not valid.
	ErrInvalid = errors.New("invalid tool server")
)

var serverNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

var reservedServerNames = map[string]struct{}{
	"js":        {},
	"notes":     {},
	"web":       {},
	"memory":    {},
	"followups": {},
}

// Store persists external MCP servers and their tool classification.
type Store struct {
	pool  *pgxpool.Pool
	creds *Credentials
}

// ServerRecord is one stored external MCP server.
type ServerRecord struct {
	Name     string
	URL      string
	Auth     string
	Trust    string
	Note     string
	Enabled  bool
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

// SaveServer is the writable form of an external MCP server.
type SaveServer struct {
	Name     string
	URL      string
	Auth     string
	Token    string
	Trust    string
	Note     string
	Enabled  *bool
	Template *string
	Tools    []ToolRecord
}

// NewStore returns a store backed by pool. creds may be nil until a bearer token is stored.
func NewStore(pool *pgxpool.Pool, creds *Credentials) *Store {
	return &Store{pool: pool, creds: creds}
}

// List returns every stored external server, ordered by name.
func (s *Store) List(ctx context.Context) ([]ServerRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT name, url, auth, trust, note, enabled, template
		FROM tool_servers
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("list tool servers: %w", err)
	}
	defer rows.Close()

	var out []ServerRecord

	for rows.Next() {
		rec, err := scanServer(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tool servers: %w", err)
	}

	for i := range out {
		tools, err := s.listTools(ctx, out[i].Name)
		if err != nil {
			return nil, err
		}

		out[i].Tools = tools
	}

	return out, nil
}

// Get returns one stored server. ok is false when no row exists.
func (s *Store) Get(ctx context.Context, name string) (ServerRecord, bool, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT name, url, auth, trust, note, enabled, template
		FROM tool_servers
		WHERE name = $1
	`, name)

	rec, err := scanServer(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return ServerRecord{}, false, nil
	}

	if err != nil {
		return ServerRecord{}, false, err
	}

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

	if err := s.write(ctx, rec, in.Token, true); err != nil {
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

	_, exists, err := s.Get(ctx, name)
	if err != nil {
		return ServerRecord{}, err
	}

	if !exists {
		return ServerRecord{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	if err := s.write(ctx, rec, in.Token, false); err != nil {
		return ServerRecord{}, err
	}

	got, _, err := s.Get(ctx, name)

	return got, err
}

// Delete removes a server, its tools and its credentials.
func (s *Store) Delete(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM tool_servers WHERE name = $1`, name)
	if err != nil {
		return fmt.Errorf("delete tool server %s: %w", name, err)
	}

	if tag.RowsAffected() == 0 {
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

// DiscoverDisabled inserts a newly published tool as disabled when it is not stored yet.
func (s *Store) DiscoverDisabled(ctx context.Context, server, tool string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO tool_server_tools (server, tool, access, approval, enabled)
		VALUES ($1, $2, 'impure', 'manual', false)
		ON CONFLICT (server, tool) DO NOTHING
	`, server, tool)
	if err != nil {
		return fmt.Errorf("store discovered tool %s/%s: %w", server, tool, err)
	}

	return nil
}

func (s *Store) write(ctx context.Context, rec ServerRecord, token string, creating bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tool server write: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if creating {
		_, err = tx.Exec(ctx, `
			INSERT INTO tool_servers (name, url, auth, trust, note, enabled, template, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
		`, rec.Name, rec.URL, rec.Auth, rec.Trust, rec.Note, rec.Enabled, rec.Template)
	} else {
		_, err = tx.Exec(ctx, `
			UPDATE tool_servers
			SET url = $2, auth = $3, trust = $4, note = $5, enabled = $6, template = $7, updated_at = now()
			WHERE name = $1
		`, rec.Name, rec.URL, rec.Auth, rec.Trust, rec.Note, rec.Enabled, rec.Template)
	}

	if err != nil {
		return fmt.Errorf("store tool server %s: %w", rec.Name, err)
	}

	if rec.Tools != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM tool_server_tools WHERE server = $1`, rec.Name); err != nil {
			return fmt.Errorf("replace tools for %s: %w", rec.Name, err)
		}

		for _, tool := range rec.Tools {
			_, err := tx.Exec(ctx, `
				INSERT INTO tool_server_tools (server, tool, access, approval, enabled)
				VALUES ($1, $2, $3, $4, $5)
			`, rec.Name, tool.Name, tool.Access, tool.Approval, tool.Enabled)
			if err != nil {
				return fmt.Errorf("store tool %s/%s: %w", rec.Name, tool.Name, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tool server %s: %w", rec.Name, err)
	}

	return s.writeToken(ctx, rec, token, creating)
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

func (s *Store) listTools(ctx context.Context, server string) ([]ToolRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT tool, access, approval, enabled
		FROM tool_server_tools
		WHERE server = $1
		ORDER BY tool
	`, server)
	if err != nil {
		return nil, fmt.Errorf("list tools for %s: %w", server, err)
	}
	defer rows.Close()

	var out []ToolRecord

	for rows.Next() {
		var tool ToolRecord
		if err := rows.Scan(&tool.Name, &tool.Access, &tool.Approval, &tool.Enabled); err != nil {
			return nil, fmt.Errorf("scan tool for %s: %w", server, err)
		}

		out = append(out, tool)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tools for %s: %w", server, err)
	}

	return out, nil
}

type serverScanner interface {
	Scan(dest ...any) error
}

func scanServer(row serverScanner) (ServerRecord, error) {
	var rec ServerRecord
	if err := row.Scan(&rec.Name, &rec.URL, &rec.Auth, &rec.Trust, &rec.Note, &rec.Enabled, &rec.Template); err != nil {
		return ServerRecord{}, err
	}

	return rec, nil
}

func normalizeSave(in SaveServer, creating bool) (ServerRecord, error) {
	name := strings.TrimSpace(in.Name)
	if !serverNamePattern.MatchString(name) {
		return ServerRecord{}, fmt.Errorf("%w: name must be a lowercase identifier", ErrInvalid)
	}

	if _, reserved := reservedServerNames[name]; reserved {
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
	case "none", "bearer":
	case "oauth":
		return ServerRecord{}, fmt.Errorf("%w: oauth is not available yet", ErrInvalid)
	default:
		return ServerRecord{}, fmt.Errorf("%w: auth must be none or bearer", ErrInvalid)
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
