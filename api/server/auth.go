package api

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
)

// GetAuthStatus reports whether the one account still needs to be created.
func (s *Server) GetAuthStatus(c fiber.Ctx) error {
	required, err := s.account.SetupRequired(c.Context())
	if err != nil {
		return err
	}

	return c.JSON(apitypes.AuthStatus{SetupRequired: required})
}

// SetupAccount creates the one account and returns the first token pair.
func (s *Server) SetupAccount(c fiber.Ctx) error {
	var req apitypes.PasswordRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	tokens, err := s.account.Setup(c.Context(), req.Password)
	if err != nil {
		return authError(err)
	}

	return c.Status(http.StatusCreated).JSON(tokenResponse(tokens))
}

// Login checks the password and returns a token pair.
func (s *Server) Login(c fiber.Ctx) error {
	var req apitypes.PasswordRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	tokens, err := s.account.Login(c.Context(), req.Password)
	if err != nil {
		return authError(err)
	}

	return c.JSON(tokenResponse(tokens))
}

// RefreshTokens rotates the refresh token and returns a new pair.
func (s *Server) RefreshTokens(c fiber.Ctx) error {
	var req apitypes.RefreshRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	tokens, err := s.account.Refresh(c.Context(), req.RefreshToken)
	if err != nil {
		return authError(err)
	}

	return c.JSON(tokenResponse(tokens))
}

// Logout revokes the refresh token.
func (s *Server) Logout(c fiber.Ctx) error {
	var req apitypes.RefreshRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	if err := s.account.Logout(c.Context(), req.RefreshToken); err != nil {
		return authError(err)
	}

	return c.SendStatus(http.StatusNoContent)
}

func tokenResponse(tokens auth.Tokens) apitypes.TokenResponse {
	return apitypes.TokenResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresIn:    tokens.ExpiresIn,
	}
}

func authError(err error) error {
	switch {
	case errors.Is(err, auth.ErrWeakPassword):
		return fiber.NewError(http.StatusBadRequest, err.Error())
	case errors.Is(err, auth.ErrAccountExists):
		return fiber.NewError(http.StatusConflict, err.Error())
	case errors.Is(err, auth.ErrNoAccount), errors.Is(err, auth.ErrInvalidPassword), errors.Is(err, auth.ErrInvalidToken):
		return fiber.NewError(http.StatusUnauthorized, "unauthorized")
	default:
		return err
	}
}
