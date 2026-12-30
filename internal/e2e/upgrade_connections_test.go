package e2e

// An upgrade keeps the connections: the key a person had before (mcp-token, mcp.json) still opens the MCP server in the new build, a
// connection made in the new build still works after the next restart, and removing one touches nothing else. Run with the same
// HALYARD_OLD_BINS and HALYARD_NEW_BIN as the other upgrade tests.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func mcpInfo(t *testing.T, dir string) (url, tok string) {
	t.Helper()
	for i := 0; i < 60; i++ {
		if b, err := os.ReadFile(filepath.Join(dir, "mcp.json")); err == nil {
			var in struct{ URL, Token string }
			if json.Unmarshal(b, &in) == nil && in.URL != "" {
				return in.URL, in.Token
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("no mcp.json")
	return "", ""
}

func mcpWorks(url, key string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "up", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: url, HTTPClient: &http.Client{Transport: bearer{key}}}, nil)
	if err != nil {
		return false
	}
	defer cs.Close()
	_, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_accounts"})
	return err == nil
}

func TestUpgradeKeepsConnections(t *testing.T) {
	bins := os.Getenv("HALYARD_OLD_BINS")
	newBin := os.Getenv("HALYARD_NEW_BIN")
	if bins == "" || newBin == "" {
		t.Skip("HALYARD_OLD_BINS and HALYARD_NEW_BIN not set")
	}
	env := []string{"HALYARD_MCP_ADDR=127.0.0.1:0"}
	for _, spec := range strings.Split(bins, ",") {
		ver, bin, _ := strings.Cut(spec, "=")
		t.Run(ver, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "halyard")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			old := startDaemonEnv(t, bin, dir, env...)
			url0, tok0 := mcpInfo(t, dir)
			if !mcpWorks(url0, tok0) {
				old.stop()
				t.Fatal("the old release's own key does not work, so there is nothing to keep")
			}
			old.stop()
			_ = os.Remove(filepath.Join(dir, "mcp.json"))

			d := startDaemonEnv(t, newBin, dir, env...)
			url1, tok1 := mcpInfo(t, dir)
			if tok1 != tok0 || !mcpWorks(url1, tok0) {
				d.stop()
				t.Fatal("the key from before the upgrade no longer opens the MCP server")
			}
			var made struct{ Connection struct{ ID string } }
			if err := d.call("POST", "/api/connections/connect", map[string]string{"program": "other", "name": "Kept app"}, &made); err != nil {
				d.stop()
				t.Fatal(err)
			}
			var setup struct {
				Setup []struct{ Text string }
			}
			// the key is shown once, in the setup text: pull it out of the config
			_ = d.call("POST", "/api/connections/connect", map[string]string{"program": "other", "name": "Second app"}, &setup)
			d.stop()
			_ = os.Remove(filepath.Join(dir, "mcp.json"))

			d2 := startDaemonEnv(t, newBin, dir, env...)
			defer d2.stop()
			url2, _ := mcpInfo(t, dir)
			if !mcpWorks(url2, tok0) {
				t.Fatal("the original key stopped working after a restart")
			}
			var list struct{ Items []struct{ ID, Name string } }
			if err := d2.call("GET", "/api/connections", nil, &list); err != nil {
				t.Fatal(err)
			}
			names := map[string]bool{}
			for _, c := range list.Items {
				names[c.Name] = true
			}
			if !names["Kept app"] || !names["Second app"] || !names["Original"] {
				t.Fatalf("the list after a restart: %+v", list.Items)
			}
			if err := d2.call("POST", "/api/connections/revoke", map[string]string{"id": made.Connection.ID}, nil); err != nil {
				t.Fatal(err)
			}
			if !mcpWorks(url2, tok0) {
				t.Fatal("removing a connection stopped the original key")
			}
		})
	}
}
