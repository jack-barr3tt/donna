package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/tools"
)

// ListTools returns tool servers with health and each stored tool.
func (s *Server) ListTools(c fiber.Ctx) error {
	if s.tools == nil {
		return c.Status(http.StatusOK).JSON([]apitypes.ToolServer{})
	}

	status := s.tools.Status()
	sort.Slice(status, func(i, j int) bool { return status[i].Name < status[j].Name })

	counts := map[string]storeCounts{}

	if s.plans != nil {
		listed, err := s.plans.DecisionCounts(c.Context())
		if err != nil {
			return err
		}

		for _, item := range listed {
			counts[item.Server+"/"+item.Tool] = storeCounts{approved: item.Approved, rejected: item.Rejected}
		}
	}

	out := make([]apitypes.ToolServer, 0, len(status))
	for _, srv := range status {
		item := toAPIToolServer(srv)
		for i, tool := range item.Tools {
			if got, ok := counts[srv.Name+"/"+tool.Name]; ok {
				item.Tools[i].ApprovedCount = got.approved
				item.Tools[i].RejectedCount = got.rejected
			}
		}

		out = append(out, item)
	}

	return c.Status(http.StatusOK).JSON(out)
}

type storeCounts struct {
	approved int
	rejected int
}

// SetToolRule sets an impure tool to auto or manual.
func (s *Server) SetToolRule(c fiber.Ctx, server, tool string) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusInternalServerError, "tool catalogue is not configured")
	}

	var req apitypes.SetToolRuleRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	if err := s.tools.SetRule(c.Context(), server, tool, string(req.Mode)); err != nil {
		return toolServerError(err)
	}

	return c.SendStatus(http.StatusNoContent)
}

// ProbeToolServer connects to a candidate MCP URL and lists its tools without saving.
func (s *Server) ProbeToolServer(c fiber.Ctx) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusInternalServerError, "tool catalogue is not configured")
	}

	var req apitypes.ProbeToolServerRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	in := tools.ProbeInput{
		URL:   deref(req.Url),
		Token: deref(req.Token),
	}
	if req.Transport != nil {
		in.Transport = string(*req.Transport)
	}

	if req.Command != nil {
		in.Command = *req.Command
	}

	if req.Args != nil {
		in.Args = *req.Args
	}

	if req.Env != nil {
		in.Env = envFromAPI(*req.Env)
	}

	got, err := s.tools.Probe(c.Context(), in)
	if err != nil {
		return toolServerError(err)
	}

	out := apitypes.ProbeToolServerResponse{
		Auth:      apitypes.ProbeToolServerResponseAuth(got.Auth),
		Transport: apitypes.ProbeToolServerResponseTransport(got.Transport),
		Tools:     make([]apitypes.ProbeTool, 0, len(got.Tools)),
	}
	for _, tool := range got.Tools {
		item := apitypes.ProbeTool{Name: tool.Name}
		if tool.Description != "" {
			desc := tool.Description
			item.Description = &desc
		}

		if len(tool.InputSchema) > 0 {
			var schema map[string]any
			if err := json.Unmarshal(tool.InputSchema, &schema); err == nil {
				item.InputSchema = &schema
			}
		}

		out.Tools = append(out.Tools, item)
	}

	return c.Status(http.StatusOK).JSON(out)
}

// CreateToolServer stores an external MCP server and reloads the catalogue.
func (s *Server) CreateToolServer(c fiber.Ctx) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusInternalServerError, "tool catalogue is not configured")
	}

	var req apitypes.SaveToolServerRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	got, err := s.tools.Create(c.Context(), saveFromCreate(req))
	if err != nil {
		return toolServerError(err)
	}

	return c.Status(http.StatusCreated).JSON(toAPISavedToolServer(got))
}

// GetToolServer returns one stored external MCP server.
func (s *Server) GetToolServer(c fiber.Ctx, name string) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusNotFound, "tool server not found")
	}

	got, err := s.tools.Saved(c.Context(), name)
	if err != nil {
		return toolServerError(err)
	}

	return c.Status(http.StatusOK).JSON(toAPISavedToolServer(got))
}

// UpdateToolServer changes a stored external MCP server and reloads the catalogue.
func (s *Server) UpdateToolServer(c fiber.Ctx, name string) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusInternalServerError, "tool catalogue is not configured")
	}

	var req apitypes.UpdateToolServerRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(http.StatusBadRequest, "invalid JSON body")
	}

	got, err := s.tools.Update(c.Context(), name, saveFromUpdate(req))
	if err != nil {
		return toolServerError(err)
	}

	return c.Status(http.StatusOK).JSON(toAPISavedToolServer(got))
}

// DeleteToolServer removes a stored external MCP server and reloads the catalogue.
func (s *Server) DeleteToolServer(c fiber.Ctx, name string) error {
	if s.tools == nil {
		return fiber.NewError(http.StatusNotFound, "tool server not found")
	}

	if err := s.tools.Remove(c.Context(), name); err != nil {
		return toolServerError(err)
	}

	return c.SendStatus(http.StatusNoContent)
}

func saveFromCreate(req apitypes.SaveToolServerRequest) tools.SaveServer {
	in := tools.SaveServer{
		Name: req.Name,
		URL:  deref(req.Url),
		Note: deref(req.Note),
	}
	if req.Transport != nil {
		in.Transport = string(*req.Transport)
	}

	if req.Command != nil {
		in.Command = *req.Command
	}

	if req.Args != nil {
		in.Args = *req.Args
	}

	if req.Env != nil {
		in.Env = envFromAPI(*req.Env)
	}

	if req.Auth != nil {
		in.Auth = string(*req.Auth)
	}

	if req.Token != nil {
		in.Token = *req.Token
	}

	if req.ClientId != nil {
		in.ClientID = *req.ClientId
	}

	if req.ClientSecret != nil {
		in.ClientSecret = *req.ClientSecret
	}

	if req.Trust != nil {
		in.Trust = string(*req.Trust)
	}

	if req.Template != nil {
		in.Template = req.Template
	}

	if req.Tools != nil {
		in.Tools = classificationsFromAPI(*req.Tools)
	}

	return in
}

func saveFromUpdate(req apitypes.UpdateToolServerRequest) tools.SaveServer {
	in := tools.SaveServer{
		URL:  deref(req.Url),
		Note: deref(req.Note),
	}
	if req.Transport != nil {
		in.Transport = string(*req.Transport)
	}

	if req.Command != nil {
		in.Command = *req.Command
	}

	if req.Args != nil {
		in.Args = *req.Args
	}

	if req.Env != nil {
		in.Env = envFromAPI(*req.Env)
	}

	if req.Auth != nil {
		in.Auth = string(*req.Auth)
	}

	if req.Token != nil {
		in.Token = *req.Token
	}

	if req.ClientId != nil {
		in.ClientID = *req.ClientId
	}

	if req.ClientSecret != nil {
		in.ClientSecret = *req.ClientSecret
	}

	if req.Trust != nil {
		in.Trust = string(*req.Trust)
	}

	if req.Template != nil {
		in.Template = req.Template
	}

	if req.Tools != nil {
		in.Tools = classificationsFromAPI(*req.Tools)
	}

	return in
}

func classificationsFromAPI(in []apitypes.SaveToolClassification) []tools.ToolRecord {
	out := make([]tools.ToolRecord, 0, len(in))
	for _, tool := range in {
		rec := tools.ToolRecord{Name: tool.Name}
		if tool.Access != nil {
			rec.Access = string(*tool.Access)
		}

		if tool.Approval != nil {
			rec.Approval = string(*tool.Approval)
		}

		if tool.Enabled != nil {
			rec.Enabled = *tool.Enabled
		}

		out = append(out, rec)
	}

	return out
}

func toAPISavedToolServer(srv tools.SavedServer) apitypes.SavedToolServer {
	item := apitypes.SavedToolServer{
		Name:      srv.Name,
		Url:       srv.URL,
		Auth:      apitypes.SavedToolServerAuth(srv.Auth),
		Trust:     apitypes.SavedToolServerTrust(srv.Trust),
		TokenSet:  srv.TokenSet,
		Transport: apitypes.SavedToolServerTransport(srv.Transport),
		Tools:     make([]apitypes.SaveToolClassification, 0, len(srv.Tools)),
	}
	if srv.Command != "" {
		command := srv.Command
		item.Command = &command
	}

	if len(srv.Args) > 0 {
		args := srv.Args
		item.Args = &args
	}

	if len(srv.Env) > 0 {
		env := envToAPI(srv.Env)
		item.Env = &env
	}

	if srv.Note != "" {
		note := srv.Note
		item.Note = &note
	}

	if srv.Template != nil {
		item.Template = srv.Template
	}

	for _, tool := range srv.Tools {
		access := apitypes.SaveToolClassificationAccess(tool.Access)
		approval := apitypes.SaveToolClassificationApproval(tool.Approval)
		enabled := tool.Enabled
		item.Tools = append(item.Tools, apitypes.SaveToolClassification{
			Name:     tool.Name,
			Access:   &access,
			Approval: &approval,
			Enabled:  &enabled,
		})
	}

	return item
}

func toAPIToolServer(srv tools.ServerStatus) apitypes.ToolServer {
	item := apitypes.ToolServer{
		Name:    srv.Name,
		Healthy: srv.Healthy,
		Trust:   apitypes.ToolServerTrust(srv.Trust),
		Own:     srv.Own,
		Tools:   make([]apitypes.ToolInfo, 0, len(srv.Tools)),
	}
	if srv.Note != "" {
		note := srv.Note
		item.Note = &note
	}

	if srv.Error != "" {
		err := srv.Error
		item.Error = &err
	}

	if srv.URL != "" {
		url := srv.URL
		item.Url = &url
	}

	if srv.Template != "" {
		template := srv.Template
		item.Template = &template
	}

	if srv.Auth != "" {
		auth := apitypes.ToolServerAuth(srv.Auth)
		item.Auth = &auth
	}

	if srv.Transport != "" {
		transport := apitypes.ToolServerTransport(srv.Transport)
		item.Transport = &transport
	}

	if srv.Command != "" {
		command := srv.Command
		item.Command = &command
	}

	if len(srv.Args) > 0 {
		args := srv.Args
		item.Args = &args
	}

	if len(srv.Env) > 0 {
		env := envToAPI(srv.Env)
		item.Env = &env
	}

	if !srv.Own {
		tokenSet := srv.TokenSet
		item.TokenSet = &tokenSet
	}

	sort.Slice(srv.Tools, func(i, j int) bool { return srv.Tools[i].Name < srv.Tools[j].Name })

	for _, tool := range srv.Tools {
		info := apitypes.ToolInfo{
			Name:          tool.Name,
			Access:        apitypes.ToolInfoAccess(tool.Access),
			Enabled:       tool.Enabled,
			ApprovedCount: tool.ApprovedCount,
			RejectedCount: tool.RejectedCount,
		}
		if tool.Description != "" {
			desc := tool.Description
			info.Description = &desc
		}

		if tool.Approval != "" {
			mode := apitypes.ToolInfoApproval(tool.Approval)
			info.Approval = &mode
		}

		if tool.ApprovalSource != "" {
			src := apitypes.ToolInfoApprovalSource(tool.ApprovalSource)
			info.ApprovalSource = &src
		}

		item.Tools = append(item.Tools, info)
	}

	return item
}

func toolServerError(err error) error {
	switch {
	case errors.Is(err, tools.ErrInvalid), errors.Is(err, tools.ErrNoKey), errors.Is(err, tools.ErrOAuth), errors.Is(err, tools.ErrOAuthClient):
		return fiber.NewError(http.StatusBadRequest, err.Error())
	case errors.Is(err, tools.ErrExists):
		return fiber.NewError(http.StatusConflict, err.Error())
	case errors.Is(err, tools.ErrNotFound):
		return fiber.NewError(http.StatusNotFound, "tool server not found")
	default:
		return err
	}
}

func deref(v *string) string {
	if v == nil {
		return ""
	}

	return *v
}

func envFromAPI(in []apitypes.ToolEnvVar) []tools.EnvVar {
	out := make([]tools.EnvVar, 0, len(in))
	for _, item := range in {
		env := tools.EnvVar{Name: item.Name, Value: deref(item.Value)}
		if item.Secret != nil {
			env.Secret = *item.Secret
		}

		out = append(out, env)
	}

	return out
}

func envToAPI(in []tools.EnvVar) []apitypes.ToolEnvVar {
	out := make([]apitypes.ToolEnvVar, 0, len(in))
	for _, item := range in {
		env := apitypes.ToolEnvVar{Name: item.Name}
		if item.Value != "" {
			value := item.Value
			env.Value = &value
		}

		if item.Secret {
			secret := true
			env.Secret = &secret
		}

		if item.SecretSet {
			set := true
			env.SecretSet = &set
		}

		out = append(out, env)
	}

	return out
}
