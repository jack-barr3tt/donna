// Package servers registers Donna's own HTTP MCP servers with the catalogue.
package servers

import (
	"fmt"

	"github.com/jack-barr3tt/donna/shared/config"
	catserver "github.com/jack-barr3tt/donna/shared/servers/catalogue"
	"github.com/jack-barr3tt/donna/shared/servers/followups"
	"github.com/jack-barr3tt/donna/shared/servers/js"
	"github.com/jack-barr3tt/donna/shared/servers/memory"
	"github.com/jack-barr3tt/donna/shared/tools"
)

// RegisterOwn adds Donna's always-on MCP servers to the catalogue.
func RegisterOwn(catalogue *tools.Catalogue, cfg *config.Config) error {
	if err := register(catalogue, memory.ServerName, cfg.Memory.URL, memory.ServerNote, memory.Allow()); err != nil {
		return fmt.Errorf("register memory: %w", err)
	}

	if err := register(catalogue, js.ServerName, cfg.JS.URL, js.ServerNote, js.Allow()); err != nil {
		return fmt.Errorf("register js: %w", err)
	}

	if err := register(catalogue, followups.ServerName, cfg.Followups.URL, followups.ServerNote, followups.Allow()); err != nil {
		return fmt.Errorf("register followups: %w", err)
	}

	if err := register(catalogue, catserver.ServerName, cfg.Catalogue.URL, catserver.ServerNote, catserver.Allow()); err != nil {
		return fmt.Errorf("register catalogue: %w", err)
	}

	return nil
}

func register(catalogue *tools.Catalogue, name, url, note string, allow map[string]struct{ Access, Approval string }) error {
	classified := map[string]tools.Allow{}
	for tool, item := range allow {
		classified[tool] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	return catalogue.RegisterHTTP(tools.OwnHTTPServer{
		Name:  name,
		URL:   url,
		Trust: string(tools.TrustTrusted),
		Note:  note,
		Tools: classified,
	})
}
