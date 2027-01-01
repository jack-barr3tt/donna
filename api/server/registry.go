package api

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/registry"
)

// GetRegistryHome returns mcp.tc categories with their most popular servers.
func (s *Server) GetRegistryHome(c fiber.Ctx) error {
	if s.registry == nil {
		return fiber.NewError(http.StatusInternalServerError, "mcp registry is not configured")
	}

	got, err := s.registry.Home(c.Context())
	if err != nil {
		return registryError(err)
	}

	out := apitypes.RegistryHome{
		Categories: make([]apitypes.RegistryCategory, 0, len(got.Categories)),
	}
	for _, category := range got.Categories {
		out.Categories = append(out.Categories, toAPIRegistryCategory(category, false))
	}

	return c.Status(http.StatusOK).JSON(out)
}

// GetRegistryCategory returns servers in one mcp.tc category.
func (s *Server) GetRegistryCategory(c fiber.Ctx, slug string, params GetRegistryCategoryParams) error {
	page, err := parseListPage(params.Limit, params.Offset)
	if err != nil {
		return err
	}

	if s.registry == nil {
		return fiber.NewError(http.StatusInternalServerError, "mcp registry is not configured")
	}

	got, err := s.registry.Category(c.Context(), slug)
	if err != nil {
		return registryError(err)
	}

	servers, hasMore := slicePage(got.Servers, page)
	got.Servers = servers

	return c.Status(http.StatusOK).JSON(toAPIRegistryCategory(got, hasMore))
}

// SearchRegistryServers returns matching mcp.tc servers in popularity order.
func (s *Server) SearchRegistryServers(c fiber.Ctx, params SearchRegistryServersParams) error {
	page, err := parseListPage(params.Limit, params.Offset)
	if err != nil {
		return err
	}

	if s.registry == nil {
		return fiber.NewError(http.StatusInternalServerError, "mcp registry is not configured")
	}

	got, err := s.registry.Search(c.Context(), params.Q)
	if err != nil {
		return registryError(err)
	}

	total := len(got)
	got, hasMore := slicePage(got, page)

	out := apitypes.RegistryServerList{
		Servers: make([]apitypes.RegistryServer, 0, len(got)),
		HasMore: hasMore,
		Total:   total,
	}
	for _, server := range got {
		out.Servers = append(out.Servers, toAPIRegistryServer(server))
	}

	return c.Status(http.StatusOK).JSON(out)
}

// GetRegistryServer returns one mcp.tc listing, including the vendor endpoint.
func (s *Server) GetRegistryServer(c fiber.Ctx, slug string) error {
	if s.registry == nil {
		return fiber.NewError(http.StatusInternalServerError, "mcp registry is not configured")
	}

	got, err := s.registry.Listing(c.Context(), slug)
	if err != nil {
		return registryError(err)
	}

	return c.Status(http.StatusOK).JSON(toAPIRegistryServer(got))
}

func toAPIRegistryCategory(in registry.Category, hasMore bool) apitypes.RegistryCategory {
	out := apitypes.RegistryCategory{
		Slug:    in.Slug,
		Name:    in.Name,
		Servers: make([]apitypes.RegistryServer, 0, len(in.Servers)),
		HasMore: hasMore,
		Total:   in.Total,
	}
	for _, server := range in.Servers {
		out.Servers = append(out.Servers, toAPIRegistryServer(server))
	}

	return out
}

func toAPIRegistryServer(in registry.Server) apitypes.RegistryServer {
	out := apitypes.RegistryServer{
		Name:        in.Name,
		Installable: in.Installable,
		Remotes:     make([]apitypes.RegistryRemote, 0, len(in.Remotes)),
	}
	if in.Title != "" {
		title := in.Title
		out.Title = &title
	}

	if in.Description != "" {
		desc := in.Description
		out.Description = &desc
	}

	if in.Category != "" {
		category := in.Category
		out.Category = &category
	}

	if in.ListingURL != "" {
		listing := in.ListingURL
		out.ListingUrl = &listing
	}

	if in.IconURL != "" {
		icon := in.IconURL
		out.IconUrl = &icon
	}

	if in.Reason != "" {
		reason := in.Reason
		out.Reason = &reason
	}

	if in.Local != nil {
		local := toAPIRegistryLocal(*in.Local)
		out.Local = &local
	}

	for _, remote := range in.Remotes {
		out.Remotes = append(out.Remotes, toAPIRegistryRemote(remote))
	}

	return out
}

func toAPIRegistryLocal(in registry.Local) apitypes.RegistryLocal {
	out := apitypes.RegistryLocal{
		Command:     in.Command,
		Args:        in.Args,
		Installable: in.Installable,
		Env:         make([]apitypes.RegistryLocalEnv, 0, len(in.Env)),
	}
	if out.Args == nil {
		out.Args = []string{}
	}

	if in.Reason != "" {
		reason := in.Reason
		out.Reason = &reason
	}

	for _, item := range in.Env {
		env := apitypes.RegistryLocalEnv{
			Name:     item.Name,
			Required: item.Required,
			Secret:   item.Secret,
		}
		if item.Description != "" {
			desc := item.Description
			env.Description = &desc
		}

		if item.Placeholder != "" {
			placeholder := item.Placeholder
			env.Placeholder = &placeholder
		}

		out.Env = append(out.Env, env)
	}

	return out
}

func toAPIRegistryRemote(in registry.Remote) apitypes.RegistryRemote {
	out := apitypes.RegistryRemote{
		Type:        in.Type,
		Url:         in.URL,
		Installable: in.Installable,
		Bearer:      in.Bearer,
		Variables:   make([]apitypes.RegistryVariable, 0, len(in.Variables)),
		Headers:     make([]apitypes.RegistryHeader, 0, len(in.Headers)),
	}
	if in.Reason != "" {
		reason := in.Reason
		out.Reason = &reason
	}

	if in.BearerHint != "" {
		hint := in.BearerHint
		out.BearerHint = &hint
	}

	for _, variable := range in.Variables {
		item := apitypes.RegistryVariable{
			Name:     variable.Name,
			Required: variable.Required,
			Secret:   variable.Secret,
		}
		if variable.Description != "" {
			desc := variable.Description
			item.Description = &desc
		}

		if variable.Default != "" {
			value := variable.Default
			item.Default = &value
		}

		if variable.Placeholder != "" {
			placeholder := variable.Placeholder
			item.Placeholder = &placeholder
		}

		if len(variable.Choices) > 0 {
			choices := variable.Choices
			item.Choices = &choices
		}

		out.Variables = append(out.Variables, item)
	}

	for _, header := range in.Headers {
		item := apitypes.RegistryHeader{
			Name:     header.Name,
			Required: header.Required,
			Secret:   header.Secret,
		}
		if header.Description != "" {
			desc := header.Description
			item.Description = &desc
		}

		if header.Value != "" {
			value := header.Value
			item.Value = &value
		}

		out.Headers = append(out.Headers, item)
	}

	return out
}

func registryError(err error) error {
	switch {
	case errors.Is(err, registry.ErrInvalid):
		return fiber.NewError(http.StatusBadRequest, err.Error())
	case errors.Is(err, registry.ErrNotFound):
		return fiber.NewError(http.StatusNotFound, "registry server not found")
	case errors.Is(err, registry.ErrUnavailable):
		return fiber.NewError(http.StatusBadGateway, "mcp registry is unavailable")
	default:
		return err
	}
}
