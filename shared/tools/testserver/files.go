package testserver

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type pendingUpload struct {
	fileID string
	size   int64
	name   string
	token  string
}

type fileArg struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MIMEType string `json:"mimeType"`
	Size     int64  `json:"size"`
	Data     string `json:"data"`
}

type photoIn struct {
	Name string  `json:"name"`
	File fileArg `json:"file"`
}

func (s *Server) photo(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	s.record(req)

	var in photoIn
	if req != nil && req.Params != nil && len(req.Params.Arguments) > 0 {
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
			return toolError("photo arguments are invalid"), nil
		}
	}

	if req != nil && req.Params != nil && req.Params.RequestState != "" {
		return s.finishPhoto(req.Params.RequestState, in)
	}

	if in.File.Size == 0 {
		s.mu.Lock()
		s.photos = append(s.photos, nil)
		s.mu.Unlock()

		return photoOK(in.Name, 0), nil
	}

	if in.File.Data != "" {
		raw, err := base64.StdEncoding.DecodeString(in.File.Data)
		if err != nil {
			return toolError("photo data is not valid base64"), nil
		}

		if int64(len(raw)) != in.File.Size {
			return toolError("photo size does not match the bytes"), nil
		}

		s.mu.Lock()
		s.photos = append(s.photos, raw)
		s.mu.Unlock()

		return photoOK(in.Name, len(raw)), nil
	}

	token, err := randomToken()
	if err != nil {
		return nil, err
	}

	state, err := randomToken()
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.pending[state] = pendingUpload{
		fileID: in.File.ID,
		size:   in.File.Size,
		name:   in.Name,
		token:  token,
	}
	s.mu.Unlock()

	return &mcp.CallToolResult{
		RequestState: state,
		Meta: mcp.Meta{
			filesExtension: map[string]any{
				"uploads": []map[string]any{{
					"fileId":      in.File.ID,
					"path":        "/uploads/" + token,
					"credentials": "omit",
				}},
			},
		},
	}, nil
}

func (s *Server) finishPhoto(state string, in photoIn) (*mcp.CallToolResult, error) {
	s.mu.Lock()

	pending, ok := s.pending[state]
	if ok {
		delete(s.pending, state)
	}

	raw := s.uploads[pending.token]
	if ok {
		delete(s.uploads, pending.token)
	}
	s.mu.Unlock()

	if !ok {
		return toolError("photo upload was not recognised"), nil
	}

	if int64(len(raw)) != pending.size {
		return toolError("photo bytes have not arrived"), nil
	}

	s.mu.Lock()
	s.photos = append(s.photos, append([]byte(nil), raw...))
	s.mu.Unlock()

	name := in.Name
	if name == "" {
		name = pending.name
	}

	return photoOK(name, len(raw)), nil
}

func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := strings.TrimPrefix(r.URL.Path, "/uploads/")
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		http.Error(w, "could not read body", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	s.uploads[token] = body
	s.mu.Unlock()

	w.WriteHeader(http.StatusNoContent)
}

func photoOK(name string, n int) *mcp.CallToolResult {
	if name == "" {
		name = "a rubber duck"
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("attached a %d byte photo to %s", n, name)},
		},
	}
}

func toolError(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}

func randomToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}

	return hex.EncodeToString(b[:]), nil
}
