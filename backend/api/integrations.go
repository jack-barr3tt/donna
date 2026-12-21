package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/backend/integrations"
)

// ListIntegrations returns registered integrations and their health.
func (s *Server) ListIntegrations(c fiber.Ctx) error {
	if s.integrations == nil {
		return c.Status(http.StatusOK).JSON([]IntegrationStatus{})
	}
	got := s.integrations.Status(c.Context())
	out := make([]IntegrationStatus, 0, len(got))
	for _, st := range got {
		item := IntegrationStatus{
			Name:    st.Name,
			Enabled: st.Enabled,
			Healthy: st.Healthy,
		}
		if st.Error != "" {
			errText := st.Error
			item.Error = &errText
		}
		out = append(out, item)
	}
	return c.Status(http.StatusOK).JSON(out)
}

// SetIntegrations sets the registry used by GET /integrations.
func (s *Server) SetIntegrations(reg *integrations.Registry) {
	s.integrations = reg
}
