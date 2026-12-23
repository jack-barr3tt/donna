package api

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/jack-barr3tt/donna/backend/auth"
)

// ListRobots returns robots that have not been revoked.
func (s *Server) ListRobots(c fiber.Ctx) error {
	robots, err := s.robots.ListRobots(c.Context())
	if err != nil {
		return err
	}

	out := make([]Robot, 0, len(robots))
	for _, robot := range robots {
		out = append(out, toAPIRobot(robot))
	}

	return c.Status(http.StatusOK).JSON(out)
}

// CreateRobot stores a named robot and returns its credential once.
func (s *Server) CreateRobot(c fiber.Ctx) error {
	var req CreateRobotRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	created, err := s.robots.CreateRobot(c.Context(), req.Name)
	if err != nil {
		if errors.Is(err, auth.ErrRobotName) {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}

		return err
	}

	return c.Status(http.StatusCreated).JSON(CreatedRobot{
		Id:         openapi_types.UUID(created.ID),
		Name:       created.Name,
		CreatedAt:  created.CreatedAt,
		Credential: created.Credential,
	})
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

func toAPIRobot(robot auth.Robot) Robot {
	return Robot{
		Id:        openapi_types.UUID(robot.ID),
		Name:      robot.Name,
		CreatedAt: robot.CreatedAt,
	}
}
