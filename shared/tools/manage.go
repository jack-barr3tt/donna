package tools

import (
	"context"
	"fmt"
	"strings"
)

// SavedServer is one stored external server as the API returns it. The bearer token is never included.
type SavedServer struct {
	Name      string
	URL       string
	Auth      string
	Trust     Trust
	Note      string
	Template  *string
	TokenSet  bool
	Transport string
	Command   string
	Args      []string
	Env       []EnvVar
	Tools     []ToolRecord
}

// Create stores an external server and reloads the catalogue.
func (c *Catalogue) Create(ctx context.Context, in SaveServer) (SavedServer, error) {
	if c.opt.Store == nil {
		return SavedServer{}, fmt.Errorf("tool server store is not configured")
	}

	if _, reserved := reservedServerNames[in.Name]; reserved {
		return SavedServer{}, fmt.Errorf("%w: %s is reserved", ErrInvalid, in.Name)
	}

	c.mu.Lock()
	if existing, ok := c.servers[in.Name]; ok && existing.own {
		c.mu.Unlock()
		return SavedServer{}, fmt.Errorf("%w: %s is reserved", ErrInvalid, in.Name)
	}
	c.mu.Unlock()

	in, err := c.prepareSave(in)
	if err != nil {
		return SavedServer{}, err
	}

	rec, err := c.opt.Store.Create(ctx, in)
	if err != nil {
		return SavedServer{}, err
	}

	if err := c.Reload(ctx); err != nil {
		return SavedServer{}, err
	}

	return c.savedFromRecord(ctx, rec)
}

// Update changes a stored external server and reloads the catalogue.
func (c *Catalogue) Update(ctx context.Context, name string, in SaveServer) (SavedServer, error) {
	if c.opt.Store == nil {
		return SavedServer{}, fmt.Errorf("tool server store is not configured")
	}

	got, exists, err := c.opt.Store.Get(ctx, name)
	if err != nil {
		return SavedServer{}, err
	}

	if !exists {
		return SavedServer{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	if got.Own {
		return SavedServer{}, fmt.Errorf("%w: %s is reserved", ErrInvalid, name)
	}

	in.Name = name
	if in.Transport == "" {
		in.Transport = got.Transport
	}

	if in.Transport == TransportStdio {
		if in.Command == "" {
			in.Command = got.Command
		}

		if in.Args == nil {
			in.Args = got.Args
		}

		if in.Env == nil {
			env, envErr := c.opt.Store.EnvVars(ctx, got)
			if envErr != nil {
				return SavedServer{}, envErr
			}

			in.Env = env
		}

		if in.URL == "" {
			in.URL = got.URL
		}
	}

	in, err = c.prepareSave(in)
	if err != nil {
		return SavedServer{}, err
	}

	rec, err := c.opt.Store.Update(ctx, name, in)
	if err != nil {
		return SavedServer{}, err
	}

	if err := c.Reload(ctx); err != nil {
		return SavedServer{}, err
	}

	return c.savedFromRecord(ctx, rec)
}

// Remove deletes a stored external server and reloads the catalogue.
func (c *Catalogue) Remove(ctx context.Context, name string) error {
	if c.opt.Store == nil {
		return fmt.Errorf("tool server store is not configured")
	}

	if err := c.opt.Store.Delete(ctx, name); err != nil {
		return err
	}

	return c.Reload(ctx)
}

// Saved returns one stored external server without its bearer token.
func (c *Catalogue) Saved(ctx context.Context, name string) (SavedServer, error) {
	if c.opt.Store == nil {
		return SavedServer{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	rec, ok, err := c.opt.Store.Get(ctx, name)
	if err != nil {
		return SavedServer{}, err
	}

	if !ok {
		return SavedServer{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}

	if rec.Own {
		return SavedServer{}, fmt.Errorf("%w: %s is reserved", ErrInvalid, name)
	}

	return c.savedFromRecord(ctx, rec)
}

func (c *Catalogue) savedFromRecord(ctx context.Context, rec ServerRecord) (SavedServer, error) {
	tokenSet := false

	if c.opt.Store != nil {
		switch rec.Auth {
		case "bearer":
			ok, err := c.opt.Store.TokenSet(ctx, rec.Name)
			if err != nil {
				return SavedServer{}, err
			}

			tokenSet = ok
		case "oauth":
			ok, err := c.opt.Store.OAuthTokenSet(ctx, rec.Name)
			if err != nil {
				return SavedServer{}, err
			}

			tokenSet = ok
		}
	}

	trust := TrustUntrusted
	if rec.Trust == string(TrustTrusted) {
		trust = TrustTrusted
	}

	tools := rec.Tools
	if tools == nil {
		tools = []ToolRecord{}
	}

	env := []EnvVar{}

	if rec.Transport == TransportStdio && c.opt.Store != nil {
		listed, err := c.opt.Store.EnvVars(ctx, rec)
		if err != nil {
			return SavedServer{}, err
		}

		env = listed
	}

	args := rec.Args
	if args == nil {
		args = []string{}
	}

	transport := rec.Transport
	if transport == "" {
		transport = TransportStreamableHTTP
	}

	return SavedServer{
		Name:      rec.Name,
		URL:       rec.URL,
		Auth:      rec.Auth,
		Trust:     trust,
		Note:      rec.Note,
		Template:  rec.Template,
		TokenSet:  tokenSet,
		Transport: transport,
		Command:   rec.Command,
		Args:      args,
		Env:       env,
		Tools:     tools,
	}, nil
}

func (c *Catalogue) prepareSave(in SaveServer) (SaveServer, error) {
	transport := in.Transport
	if transport == "" {
		transport = TransportStreamableHTTP
	}

	if transport != TransportStdio {
		return in, nil
	}

	if strings.TrimSpace(c.opt.MCPRunnerURL) == "" {
		return SaveServer{}, fmt.Errorf("%w: mcp-runner URL is not configured", ErrInvalid)
	}

	command := strings.TrimSpace(in.Command)
	if command != "npx" && command != "uvx" {
		return SaveServer{}, fmt.Errorf("%w: command must be npx or uvx", ErrInvalid)
	}

	in.Transport = TransportStdio
	in.Command = command
	in.URL = MCPRunnerMCPURL(c.opt.MCPRunnerURL, in.Name)
	in.Auth = "none"

	return in, nil
}
