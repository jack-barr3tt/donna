package api

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
)

// ListRobots returns robots that have not been revoked.
func (s *Server) ListRobots(c fiber.Ctx) error {
	robots, err := s.robots.ListRobots(c.Context())
	if err != nil {
		return err
	}

	out := make([]apitypes.Robot, 0, len(robots))
	for _, robot := range robots {
		out = append(out, toAPIRobot(robot))
	}

	return c.Status(http.StatusOK).JSON(out)
}

// CreateRobot stores a named robot and returns its credential once.
func (s *Server) CreateRobot(c fiber.Ctx) error {
	var req apitypes.CreateRobotRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	if err := validateRobotEndpoints(req.Endpoints); err != nil {
		return err
	}

	created, err := s.robots.CreateRobot(c.Context(), req.Name, req.Endpoints)
	if err != nil {
		if errors.Is(err, auth.ErrRobotName) || errors.Is(err, auth.ErrRobotEndpoint) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	return c.Status(http.StatusCreated).JSON(apitypes.CreatedRobot{
		Id:         openapi_types.UUID(created.ID),
		Name:       created.Name,
		Endpoints:  created.Endpoints,
		CreatedAt:  created.CreatedAt,
		Credential: created.Credential,
	})
}

// UpdateRobot replaces the operation IDs a robot JWT may call.
func (s *Server) UpdateRobot(c fiber.Ctx, id RobotId) error {
	var req apitypes.UpdateRobotRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	if err := validateRobotEndpoints(req.Endpoints); err != nil {
		return err
	}

	robot, err := s.robots.UpdateRobot(c.Context(), uuid.UUID(id), req.Endpoints)
	if err != nil {
		if errors.Is(err, auth.ErrRobotEndpoint) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		if errors.Is(err, auth.ErrRobotNotFound) {
			return fiber.NewError(http.StatusNotFound, "robot not found")
		}

		return err
	}

	return c.Status(http.StatusOK).JSON(toAPIRobot(robot))
}

// RevokeRobot revokes a robot so it cannot get a new JWT.
func (s *Server) RevokeRobot(c fiber.Ctx, id RobotId) error {
	if err := s.robots.RevokeRobot(c.Context(), uuid.UUID(id)); err != nil {
		if errors.Is(err, auth.ErrRobotNotFound) {
			return fiber.NewError(http.StatusNotFound, "robot not found")
		}

		return err
	}

	return c.SendStatus(http.StatusNoContent)
}

// ListRobotEndpoints returns authenticated operations a robot may be allowed to call.
func (s *Server) ListRobotEndpoints(c fiber.Ctx) error {
	ops := GrantableOperations()
	out := make([]apitypes.RobotEndpoint, 0, len(ops))

	for _, op := range ops {
		out = append(out, apitypes.RobotEndpoint{
			Id:      op.ID,
			Method:  op.Method,
			Path:    op.Path,
			Summary: op.Summary,
		})
	}

	return c.Status(http.StatusOK).JSON(out)
}

// ExchangeRobotToken checks a robot credential and returns a robot JWT.
func (s *Server) ExchangeRobotToken(c fiber.Ctx) error {
	var req apitypes.RobotCredentialRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	token, err := s.robots.ExchangeRobotCredential(c.Context(), req.Credential)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredential) {
			return fiber.NewError(http.StatusUnauthorized, "unauthorized")
		}

		return err
	}

	return c.JSON(apitypes.RobotTokenResponse{
		AccessToken: token.AccessToken,
		ExpiresIn:   token.ExpiresIn,
	})
}

func toAPIRobot(robot auth.Robot) apitypes.Robot {
	endpoints := robot.Endpoints
	if endpoints == nil {
		endpoints = []string{}
	}

	return apitypes.Robot{
		Id:        openapi_types.UUID(robot.ID),
		Name:      robot.Name,
		Endpoints: endpoints,
		CreatedAt: robot.CreatedAt,
	}
}

func validateRobotEndpoints(endpoints []string) error {
	for _, id := range endpoints {
		if !GrantableOperationID(id) {
			return fiber.NewError(http.StatusBadRequest, "unknown endpoint")
		}
	}

	return nil
}
