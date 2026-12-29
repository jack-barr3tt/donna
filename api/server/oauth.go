package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/shared/apitypes"
)

// GetOAuthClientMetadata returns Donna's Client ID Metadata Document.
func (s *Server) GetOAuthClientMetadata(c fiber.Ctx) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusInternalServerError, "tool catalogue is not configured")
	}

	doc, err := s.tools.ClientMetadataDocument()
	if err != nil {
		return toolServerError(err)
	}

	return c.Status(http.StatusOK).JSON(apitypes.OAuthClientMetadata{
		ClientId:                doc.ClientID,
		ClientName:              doc.ClientName,
		RedirectUris:            doc.RedirectURIs,
		GrantTypes:              doc.GrantTypes,
		ResponseTypes:           doc.ResponseTypes,
		TokenEndpointAuthMethod: doc.TokenEndpointAuthMethod,
	})
}

// StartToolOAuth returns the authorization URL for a stored OAuth MCP server.
func (s *Server) StartToolOAuth(c fiber.Ctx, params StartToolOAuthParams) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusInternalServerError, "tool catalogue is not configured")
	}

	authURL, err := s.tools.StartOAuth(c.Context(), params.Server)
	if err != nil {
		return toolServerError(err)
	}

	return c.Status(http.StatusOK).JSON(apitypes.ToolOAuthStartResponse{AuthorizationUrl: authURL})
}

// FinishToolOAuth exchanges the authorization code and redirects to Settings tools.
func (s *Server) FinishToolOAuth(c fiber.Ctx, params FinishToolOAuthParams) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusInternalServerError, "tool catalogue is not configured")
	}

	redirect, err := s.tools.FinishOAuth(c.Context(), deref(params.Code), deref(params.State), deref(params.Iss), deref(params.Error))
	if err != nil {
		if redirect == "" {
			redirect = "/settings/tools"
		}

		return c.Redirect().Status(http.StatusFound).To(redirect + "?oauth=error")
	}

	return c.Redirect().Status(http.StatusFound).To(redirect + "?oauth=ok")
}
