package mcprunner

import (
	"encoding/json"
	"net/http"
	"strings"
)

func (s *Service) serveProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var in probeRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	id, _, err := s.startProbe(in.Command, in.Args, in.Env)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(probeResponse{
		ID:  id,
		URL: "/probes/" + id + "/mcp",
	})
}

func (s *Service) serveProbeMCP(w http.ResponseWriter, r *http.Request) {
	id, rest, ok := probePath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodDelete && (rest == "" || rest == "/") {
		s.stopProbe(id)
		w.WriteHeader(http.StatusNoContent)

		return
	}

	if rest != "mcp" && rest != "mcp/" && !strings.HasPrefix(rest, "mcp/") {
		http.NotFound(w, r)
		return
	}

	s.mu.Lock()
	item := s.probes[id]
	s.mu.Unlock()

	if item == nil || item.handler == nil {
		http.Error(w, "stdio server is not running", http.StatusBadGateway)
		return
	}

	item.handler.ServeHTTP(w, r)
}

func (s *Service) serveMCP(w http.ResponseWriter, r *http.Request) {
	name, ok := serverNameFromPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}

	s.mu.Lock()
	item := s.children[name]
	s.mu.Unlock()

	if item == nil || item.handler == nil {
		http.Error(w, "stdio server is not running", http.StatusBadGateway)
		return
	}

	item.handler.ServeHTTP(w, r)
}

func serverNameFromPath(path string) (string, bool) {
	rest := strings.TrimPrefix(path, "/servers/")

	name, after, found := strings.Cut(rest, "/")
	if !found || name == "" {
		return "", false
	}

	if after != "mcp" && after != "mcp/" && !strings.HasPrefix(after, "mcp/") {
		return "", false
	}

	return name, true
}

func probePath(path string) (string, string, bool) {
	rest := strings.TrimPrefix(path, "/probes/")

	id, after, found := strings.Cut(rest, "/")
	if id == "" {
		return "", "", false
	}

	if !found {
		return id, "", true
	}

	return id, after, true
}
