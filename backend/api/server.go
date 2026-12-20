package api

var _ ServerInterface = (*Server)(nil)

// Server implements the generated OpenAPI handlers.
type Server struct{}

// NewServer returns the API server.
func NewServer() *Server {
	return &Server{}
}
