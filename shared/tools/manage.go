package tools

import (
	"context"
	"fmt"
)

// SavedServer is one stored external server as the API returns it. The bearer token is never included.
type SavedServer struct {
	Name     string
	URL      string
	Auth     string
	Trust    Trust
	Note     string
	Enabled  bool
	Template *string
	TokenSet bool
	Tools    []ToolRecord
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

	return SavedServer{
		Name:     rec.Name,
		URL:      rec.URL,
		Auth:     rec.Auth,
		Trust:    trust,
		Note:     rec.Note,
		Enabled:  rec.Enabled,
		Template: rec.Template,
		TokenSet: tokenSet,
		Tools:    tools,
	}, nil
}
