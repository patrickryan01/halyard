// Package app wires the core together: data directory, store, engine, API.
// The native window and the headless daemon both start it.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/patrickryan01/halyard/internal/api"
	"github.com/patrickryan01/halyard/internal/assistant"
	"github.com/patrickryan01/halyard/internal/brand"
	"github.com/patrickryan01/halyard/internal/connections"
	"github.com/patrickryan01/halyard/internal/engine"
	"github.com/patrickryan01/halyard/internal/hearthfiles"
	"github.com/patrickryan01/halyard/internal/mcpserver"
	"github.com/patrickryan01/halyard/internal/secret"
	"github.com/patrickryan01/halyard/internal/store"
	"github.com/patrickryan01/halyard/ui"

	// the provider plugins register themselves
	_ "github.com/patrickryan01/halyard/internal/providers/google"
	_ "github.com/patrickryan01/halyard/internal/providers/imap"
	_ "github.com/patrickryan01/halyard/internal/providers/jmap"
	_ "github.com/patrickryan01/halyard/internal/providers/local"
	_ "github.com/patrickryan01/halyard/internal/providers/microsoft"
	_ "github.com/patrickryan01/halyard/internal/providers/pop3"
)

type App struct {
	Dir       string
	Store     *store.Store
	Engine    *engine.Engine
	API       *api.Server
	cancel    context.CancelFunc
	MCP       mcpserver.Info
	MCPServer *mcp.Server
	Conns     *connections.Manager
	stopMCP   func()
}

// DataDir is where mail, settings and fallback secrets live.
func DataDir() (string, error) {
	if d := os.Getenv("HALYARD_DATA"); d != "" {
		return d, os.MkdirAll(d, 0o700)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(base, brand.Slug)
	return d, os.MkdirAll(d, 0o700)
}

// Start opens the store and begins syncing every account. token is empty for
// the in process native window and set for the loopback daemon.
func Start(dir, token string) (*App, error) { return StartWith(dir, token, ui.Handler(), true) }

// StartWith is Start with the front end handler and the MCP endpoint chosen by the caller. The phone app has its own native screens
// and no other program on the phone to talk to, so it passes no handler and no MCP endpoint.
func StartWith(dir, token string, front http.Handler, mcpOn bool) (*App, error) {
	st, err := store.Open(filepath.Join(dir, "mail.db"))
	if err != nil {
		return nil, err
	}
	sec := &secret.Store{Dir: filepath.Join(dir, "secrets"), NoKeyring: os.Getenv("HALYARD_NO_KEYRING") != ""}
	eng := engine.New(st, sec)
	// the log says where each saved sign-in is found at start, so a sign-in that goes missing shows up with its cause, never its value
	if accts, err := st.Accounts(); err == nil {
		for _, a := range accts {
			log.Printf("saved sign-in for %s (%s): %s", a.Email, a.Kind, sec.Where(a.ID))
		}
		if st.Setting("hearth_url", "") != "" {
			log.Printf("saved Hearth token: %s", sec.Where("hearth:token"))
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := eng.Start(ctx); err != nil {
		cancel()
		return nil, fmt.Errorf("start: %w", err)
	}
	srv := api.New(eng, brand.Version, front)
	srv.Token = token
	srv.Offline = &hearthfiles.Offline{Dir: filepath.Join(dir, "hearth")}
	srv.StartHearthSync(ctx)
	srv.StartHearthChat(ctx)
	srv.StartCalendarSync(ctx)
	srv.StartReminders(ctx)
	a := &App{Dir: dir, Store: st, Engine: eng, API: srv, cancel: cancel}
	tok, err := mcpserver.Token(dir)
	if err != nil {
		cancel()
		return nil, err
	}
	conns := connections.New(st, dir, tok)
	a.Conns = conns
	srv.Via = conns.Via
	a.MCPServer = mcpserver.New(eng, srv, brand.Slug, brand.Version, conns)
	// the MCP server is on by default; HALYARD_MCP_ADDR moves it
	if mcpOn && st.Setting("mcp", "true") == "true" && os.Getenv("HALYARD_NO_MCP_HTTP") == "" {
		addr := os.Getenv("HALYARD_MCP_ADDR")
		if addr == "" {
			addr = "127.0.0.1:8765"
		}
		info, stop, err := mcpserver.Serve(dir, addr, a.MCPServer, conns)
		if err != nil {
			cancel()
			return nil, fmt.Errorf("mcp: %w", err)
		}
		a.MCP, a.stopMCP = info, stop
		srv.MCPURL, srv.MCPToken = info.URL, info.Token
	}
	connections.Mount(srv, connections.Host{Mgr: conns, Dir: dir, URL: func() string { return a.MCP.URL }, Queued: func() map[string]string { return queuedStates(st) }})
	conns.Watch(eng.Subscribe)
	(&assistant.Service{St: st, Sec: sec, Srv: a.MCPServer, Eng: eng}).Mount(srv)
	return a, nil
}

func (a *App) Close() {
	if a.stopMCP != nil {
		a.stopMCP()
	}
	a.cancel()
	a.Engine.Stop()
	a.Store.Close()
}

func NewToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// queuedStates maps each message still in the outbox to waiting or failed, for the activity list on the Connections page.
func queuedStates(st *store.Store) map[string]string {
	out := map[string]string{}
	items, _ := st.Outbox()
	for _, it := range items {
		if it.State == "failed" {
			out[it.ID] = "failed"
		} else {
			out[it.ID] = "waiting"
		}
	}
	return out
}
