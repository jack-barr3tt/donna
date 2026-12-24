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
	defer rows.Close()

	var out []ToolServer

	for rows.Next() {
		rec, err := scanToolServer(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tool servers: %w", err)
	}

	return out, nil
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
	defer rows.Close()

	var out []ToolServerTool

	for rows.Next() {
		var tool ToolServerTool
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
