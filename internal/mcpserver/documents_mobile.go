//go:build android || ios

package mcpserver

import "github.com/modelcontextprotocol/go-sdk/mcp"

// The phone and tablet app has no editors and no MCP server of its own, so the document tools are not built into it.
func (s *Server) documents(srv *mcp.Server) {}
