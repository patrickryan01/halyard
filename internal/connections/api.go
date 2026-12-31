package connections

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/patrickryan01/halyard/internal/api"
)

// Host is what the routes need from the running app.
type Host struct {
	Mgr *Manager
	Dir string
	// URL is the address the MCP server listens on now.
	URL func() string
	// Queued maps the outbox ids still waiting or failed to their state.
	Queued func() map[string]string
}

// Mount adds the Connections routes to the web API.
func Mount(s *api.Server, h Host) {
	s.Mount("GET /api/connections", func(w http.ResponseWriter, r *http.Request) {
		api.JSON(w, map[string]any{
			"enabled":  h.URL() != "",
			"url":      h.URL(),
			"programs": Programs,
			"items":    h.Mgr.List(),
			"activity": h.Mgr.Activity(h.Queued()),
			"found":    h.found(),
		})
	})
	s.Mount("POST /api/connections/connect", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Program, Name string }
		if err := api.Decode(r, &in); err != nil {
			api.Fail(w, 400, err)
			return
		}
		p, ok := ProgramByID(in.Program)
		if !ok {
			api.Fail(w, 400, errors.New("unknown program"))
			return
		}
		if h.URL() == "" {
			api.Fail(w, 409, errors.New("the MCP server is not running in this session"))
			return
		}
		name := in.Name
		if name == "" {
			name = p.Name
		}
		// connecting a program again replaces its earlier connection, so the list does not fill with dead keys
		prev := ""
		for _, c := range h.Mgr.List() {
			if !c.Original && c.Program == p.ID && c.Name == name {
				prev = c.ID
			}
		}
		c, key, err := h.Mgr.Create(name, p.ID)
		if err != nil {
			api.Fail(w, 500, err)
			return
		}
		out := map[string]any{"connection": c}
		var res Result
		switch p.ID {
		case "claude-desktop":
			res, err = WriteClaudeDesktop(key, h.Dir)
		case "claude-code":
			res, err = WriteClaudeCode(key, h.Dir)
		case "grok-build":
			res, err = WriteGrok(key, h.Dir)
		default:
			out["setup"] = CopySetup(p.ID, key, h.URL())
		}
		if err != nil {
			_ = h.Mgr.Revoke(c.ID) // nothing was written, so the key goes too
			api.Fail(w, 422, err)
			return
		}
		if p.Mode == "oneclick" {
			out["result"] = res
		}
		if prev != "" {
			_ = h.Mgr.Revoke(prev)
			_ = h.Mgr.Rename(c.ID, name)
			c.Name = name
			out["connection"] = c
		}
		api.JSON(w, out)
	})
	s.Mount("POST /api/connections/revoke", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID string }
		if err := api.Decode(r, &in); err != nil {
			api.Fail(w, 400, err)
			return
		}
		if err := h.Mgr.Revoke(in.ID); err != nil {
			api.Fail(w, 400, err)
			return
		}
		api.JSON(w, map[string]bool{"ok": true})
	})
	s.Mount("POST /api/connections/rename", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID, Name string }
		if err := api.Decode(r, &in); err != nil {
			api.Fail(w, 400, err)
			return
		}
		if err := h.Mgr.Rename(in.ID, in.Name); err != nil {
			api.Fail(w, 400, err)
			return
		}
		api.JSON(w, map[string]bool{"ok": true})
	})
	s.Mount("POST /api/connections/reset-original", func(w http.ResponseWriter, r *http.Request) {
		if err := h.Mgr.ResetOriginal(h.URL()); err != nil {
			api.Fail(w, 500, err)
			return
		}
		api.JSON(w, map[string]bool{"ok": true})
	})
	// The key the Original connection has always had, for a program that is set up by hand.
	s.Mount("GET /api/connections/original", func(w http.ResponseWriter, r *http.Request) {
		cfg, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: map[string]any{
			"type": "http", "url": h.URL(), "headers": map[string]string{"Authorization": "Bearer " + h.Mgr.OriginalKey()}}}}, "", "  ")
		api.JSON(w, map[string]string{"url": h.URL(), "config": string(cfg)})
	})
}

// found says which programs look installed on this computer, so the page can offer the one click for those first.
func (h Host) found() map[string]bool {
	out := map[string]bool{}
	if d := filepath.Dir(ClaudeDesktopPath()); dirExists(d) {
		out["claude-desktop"] = true
	}
	out["claude-code"] = onPath("claude")
	h2, _ := os.UserHomeDir()
	out["grok-build"] = dirExists(filepath.Join(h2, ".grok")) || onPath("grok")
	return out
}

func dirExists(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }
