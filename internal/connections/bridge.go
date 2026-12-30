package connections

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type keyed struct{ tok string }

func (k keyed) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+k.tok)
	return http.DefaultTransport.RoundTrip(r)
}

// Bridge lets a program that launches MCP servers as commands (Claude Desktop, Claude Code, Grok Build) talk to the running app with its own
// key. It reads the app's address from mcp.json, so it still works when the app had to pick another port. The key comes from
// HALYARD_MCP_TOKEN; without one it falls back to the key in mcp.json.
func Bridge(ctx context.Context, dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, "mcp.json"))
	if err != nil {
		return errors.New("open Halyard once so it can start, then try again")
	}
	var raw map[string]string
	if json.Unmarshal(b, &raw) != nil || raw["url"] == "" {
		return errors.New("mcp.json is not readable")
	}
	url, tok := raw["url"], raw["token"]
	if t := strings.TrimSpace(os.Getenv("HALYARD_MCP_TOKEN")); t != "" {
		tok = t
	}
	up, err := (&mcp.StreamableClientTransport{Endpoint: url, HTTPClient: &http.Client{Transport: keyed{tok}}}).Connect(ctx)
	if err != nil {
		return errors.New("Halyard is not running or the key was revoked: " + err.Error())
	}
	down, err := (&mcp.StdioTransport{}).Connect(ctx)
	if err != nil {
		up.Close()
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var first error
	var once sync.Once
	pump := func(from, to mcp.Connection) {
		defer wg.Done()
		for {
			m, err := from.Read(ctx)
			if err == nil {
				err = to.Write(ctx, m)
			}
			if err != nil {
				once.Do(func() { first = err })
				cancel()
				return
			}
		}
	}
	wg.Add(2)
	go pump(down, up)
	go pump(up, down)
	<-ctx.Done()
	up.Close()
	down.Close()
	wg.Wait()
	return first
}
