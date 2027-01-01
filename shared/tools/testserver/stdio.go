package testserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RunStdio serves the duck-pond test server on stdin and stdout.
func RunStdio() error {
	return New().MCP().Run(context.Background(), &mcp.StdioTransport{})
}
