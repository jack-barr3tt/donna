package api

import (
	"net/http"
	"sort"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/backend/tools"
)

// ListTools returns tool servers with health and each allow-listed tool.
func (s *Server) ListTools(c fiber.Ctx) error {
	if s.tools == nil {
		return c.Status(http.StatusOK).JSON([]ToolServer{})
	}

	status := s.tools.Status()
	sort.Slice(status, func(i, j int) bool { return status[i].Name < status[j].Name })

	out := make([]ToolServer, 0, len(status))
	for _, srv := range status {
		out = append(out, toAPIToolServer(srv))
	}

	return c.Status(http.StatusOK).JSON(out)
}

func toAPIToolServer(srv tools.ServerStatus) ToolServer {
	item := ToolServer{
		Name:    srv.Name,
		Enabled: srv.Enabled,
		Healthy: srv.Healthy,
		Trust:   ToolServerTrust(srv.Trust),
		Tools:   make([]ToolInfo, 0, len(srv.Tools)),
	}
	if srv.Note != "" {
		note := srv.Note
		item.Note = &note
	}

	if srv.Error != "" {
		err := srv.Error
		item.Error = &err
	}

	sort.Slice(srv.Tools, func(i, j int) bool { return srv.Tools[i].Name < srv.Tools[j].Name })

	for _, tool := range srv.Tools {
		info := ToolInfo{
			Name:          tool.Name,
			Access:        ToolInfoAccess(tool.Access),
			ApprovedCount: tool.ApprovedCount,
			RejectedCount: tool.RejectedCount,
		}
		if tool.Description != "" {
			desc := tool.Description
			info.Description = &desc
		}

		if tool.Approval != "" {
			mode := ToolInfoApproval(tool.Approval)
			info.Approval = &mode
		}

		if tool.ApprovalSource != "" {
			src := ToolInfoApprovalSource(tool.ApprovalSource)
			info.ApprovalSource = &src
		}

		item.Tools = append(item.Tools, info)
	}

	return item
}
