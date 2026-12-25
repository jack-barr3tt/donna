package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ToolServer is one stored external MCP server.
type ToolServer struct {
	Name     string
	URL      string
	Auth     string
	Trust    string
	Note     string
	Enabled  bool
	Template *string
}

// ToolServerTool is the stored classification of one tool.
type ToolServerTool struct {
	Name     string
	Access   string
	Approval string
	Enabled  bool
}

// ListToolServers returns every stored external server, ordered by name.
func (s *Store) ListToolServers(ctx context.Context) ([]ToolServer, error) {
	rows, err := s.db.Query(ctx, `
		SELECT name, url, auth, trust, note, enabled, template
		FROM tool_servers
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("list tool servers: %w", err)
	}

	return collect(rows, "list tool servers", scanToolServer)
}

// GetToolServer returns one stored server. ok is false when no row exists.
func (s *Store) GetToolServer(ctx context.Context, name string) (ToolServer, bool, error) {
	rec, err := scanToolServer(s.db.QueryRow(ctx, `
		SELECT name, url, auth, trust, note, enabled, template
		FROM tool_servers
		WHERE name = $1
	`, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return ToolServer{}, false, nil
	}

	if err != nil {
		return ToolServer{}, false, err
	}

	return rec, true, nil
}

// InsertToolServer inserts a new server.
func (s *Store) InsertToolServer(ctx context.Context, rec ToolServer) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO tool_servers (name, url, auth, trust, note, enabled, template, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
	`, rec.Name, rec.URL, rec.Auth, rec.Trust, rec.Note, rec.Enabled, rec.Template)
	if err != nil {
		return fmt.Errorf("store tool server %s: %w", rec.Name, err)
	}

	return nil
}

// UpdateToolServer replaces a stored server.
func (s *Store) UpdateToolServer(ctx context.Context, rec ToolServer) error {
	_, err := s.db.Exec(ctx, `
		UPDATE tool_servers
		SET url = $2, auth = $3, trust = $4, note = $5, enabled = $6, template = $7, updated_at = now()
		WHERE name = $1
	`, rec.Name, rec.URL, rec.Auth, rec.Trust, rec.Note, rec.Enabled, rec.Template)
	if err != nil {
		return fmt.Errorf("store tool server %s: %w", rec.Name, err)
	}

	return nil
}

// DeleteToolServer removes a server. n is the number of rows deleted.
func (s *Store) DeleteToolServer(ctx context.Context, name string) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM tool_servers WHERE name = $1`, name)
	if err != nil {
		return 0, fmt.Errorf("delete tool server %s: %w", name, err)
	}

	return tag.RowsAffected(), nil
}

// ListToolServerTools returns stored tools for a server.
func (s *Store) ListToolServerTools(ctx context.Context, server string) ([]ToolServerTool, error) {
	rows, err := s.db.Query(ctx, `
		SELECT tool, access, approval, enabled
		FROM tool_server_tools
		WHERE server = $1
		ORDER BY tool
	`, server)
	if err != nil {
		return nil, fmt.Errorf("list tools for %s: %w", server, err)
	}

	return collectScan(rows, "list tools for "+server, func(tool *ToolServerTool) []any {
		return []any{&tool.Name, &tool.Access, &tool.Approval, &tool.Enabled}
	}, nil)
}

// ReplaceToolServerTools replaces the stored tools for a server.
func (s *Store) ReplaceToolServerTools(ctx context.Context, server string, tools []ToolServerTool) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM tool_server_tools WHERE server = $1`, server); err != nil {
		return fmt.Errorf("replace tools for %s: %w", server, err)
	}

	for _, tool := range tools {
		_, err := s.db.Exec(ctx, `
			INSERT INTO tool_server_tools (server, tool, access, approval, enabled)
			VALUES ($1, $2, $3, $4, $5)
		`, server, tool.Name, tool.Access, tool.Approval, tool.Enabled)
		if err != nil {
			return fmt.Errorf("store tool %s/%s: %w", server, tool.Name, err)
		}
	}

	return nil
}

// DiscoverToolServerTool inserts a newly published tool as disabled when it is not stored yet.
func (s *Store) DiscoverToolServerTool(ctx context.Context, server, tool string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO tool_server_tools (server, tool, access, approval, enabled)
		VALUES ($1, $2, 'impure', 'manual', false)
		ON CONFLICT (server, tool) DO NOTHING
	`, server, tool)
	if err != nil {
		return fmt.Errorf("store discovered tool %s/%s: %w", server, tool, err)
	}

	return nil
}

func scanToolServer(row rowScanner) (ToolServer, error) {
	var rec ToolServer
	if err := row.Scan(&rec.Name, &rec.URL, &rec.Auth, &rec.Trust, &rec.Note, &rec.Enabled, &rec.Template); err != nil {
		return ToolServer{}, err
	}

	return rec, nil
}

// ToolRule is the user's approval setting for one impure tool.
type ToolRule struct {
	Server string
	Tool   string
	Mode   string
}

// ListToolRules returns every stored approval rule.
func (s *Store) ListToolRules(ctx context.Context) ([]ToolRule, error) {
	rows, err := s.db.Query(ctx, `
		SELECT server, tool, mode FROM tool_rules ORDER BY server, tool
	`)
	if err != nil {
		return nil, fmt.Errorf("list tool rules: %w", err)
	}

	return collectScan(rows, "list tool rules", func(rule *ToolRule) []any {
		return []any{&rule.Server, &rule.Tool, &rule.Mode}
	}, nil)
}

// GetToolRule returns the stored mode for a tool. ok is false when no row exists.
func (s *Store) GetToolRule(ctx context.Context, server, tool string) (string, bool, error) {
	var mode string

	err := s.db.QueryRow(ctx, `
		SELECT mode FROM tool_rules WHERE server = $1 AND tool = $2
	`, server, tool).Scan(&mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("get tool rule: %w", err)
	}

	return mode, true, nil
}

// UpsertToolRule stores the approval mode for an impure tool.
func (s *Store) UpsertToolRule(ctx context.Context, server, tool, mode string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO tool_rules (server, tool, mode, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (server, tool) DO UPDATE SET mode = EXCLUDED.mode, updated_at = now()
	`, server, tool, mode)
	if err != nil {
		return fmt.Errorf("store tool rule: %w", err)
	}

	return nil
}

// GetToolServerTool returns the stored classification of one external tool.
func (s *Store) GetToolServerTool(ctx context.Context, server, tool string) (ToolServerTool, bool, error) {
	var rec ToolServerTool

	err := s.db.QueryRow(ctx, `
		SELECT tool, access, approval, enabled
		FROM tool_server_tools
		WHERE server = $1 AND tool = $2
	`, server, tool).Scan(&rec.Name, &rec.Access, &rec.Approval, &rec.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return ToolServerTool{}, false, nil
	}

	if err != nil {
		return ToolServerTool{}, false, fmt.Errorf("get tool %s/%s: %w", server, tool, err)
	}

	return rec, true, nil
}

// ToolDecisionCounts is how often each tool's calls were approved or rejected.
type ToolDecisionCounts struct {
	Server   string
	Tool     string
	Approved int
	Rejected int
}

// ListToolDecisionCounts returns approved and rejected counts per tool.
func (s *Store) ListToolDecisionCounts(ctx context.Context) ([]ToolDecisionCounts, error) {
	rows, err := s.db.Query(ctx, `
		SELECT server, tool,
		       count(*) FILTER (WHERE status = 'rejected') AS rejected,
		       count(*) FILTER (
		         WHERE decided_by IS NOT NULL AND status <> 'rejected' AND status <> 'cancelled' AND status <> 'proposed'
		       ) AS approved
		FROM tool_calls
		WHERE deleted_at IS NULL
		GROUP BY server, tool
	`)
	if err != nil {
		return nil, fmt.Errorf("count tool decisions: %w", err)
	}

	return collectScan(rows, "count tool decisions", func(item *ToolDecisionCounts) []any {
		return []any{&item.Server, &item.Tool, &item.Rejected, &item.Approved}
	}, nil)
}
