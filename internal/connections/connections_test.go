package connections

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type mem map[string]string

func (m mem) Setting(k, def string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return def
}
func (m mem) SetSetting(k, v string) error { m[k] = v; return nil }

func TestKeysAreSeparateAndRevocable(t *testing.T) {
	dir := t.TempDir()
	m := New(mem{}, dir, "originalkey")
	a, ka, _ := m.Create("Claude Desktop", "claude-desktop")
	b, kb, _ := m.Create("Claude Desktop", "claude-desktop")
	if a.Name == b.Name {
		t.Fatalf("two connections share a name: %q", a.Name)
	}
	for k, id := range map[string]string{ka: a.ID, kb: b.ID, "originalkey": OriginalID} {
		ti, err := m.Verify(context.Background(), k, nil)
		if err != nil || ti.UserID != id {
			t.Fatalf("key for %s: %v %v", id, ti, err)
		}
	}
	if _, err := m.Verify(context.Background(), "nope", nil); err == nil {
		t.Fatal("a wrong key was accepted")
	}
	if err := m.Revoke(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Verify(context.Background(), ka, nil); err == nil {
		t.Fatal("a revoked key still works")
	}
	if _, err := m.Verify(context.Background(), kb, nil); err != nil {
		t.Fatal("removing one connection stopped another")
	}
	if err := m.Revoke(OriginalID); err == nil {
		t.Fatal("the original connection can only be reset")
	}
	if raw := m.st.Setting(keyList, ""); strings.Contains(raw, kb) || strings.Contains(raw, ka) {
		t.Fatal("a key is stored in the clear")
	}
	for _, c := range m.List() {
		if c.ID == b.ID && c.Calls == 0 {
			t.Fatal("use not counted")
		}
	}
}

func TestResetOriginalKeepsMCPJSON(t *testing.T) {
	dir := t.TempDir()
	m := New(mem{}, dir, "old")
	if err := m.ResetOriginal("http://127.0.0.1:1/mcp"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Verify(context.Background(), "old", nil); err == nil {
		t.Fatal("the old original key still works")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "mcp.json"))
	if !strings.Contains(string(b), m.OriginalKey()) || !strings.Contains(string(b), "127.0.0.1:1/mcp") {
		t.Fatalf("mcp.json: %s", b)
	}
}

func TestClaudeDesktopKeepsEverythingAndBacksUp(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "Claude", "claude_desktop_config.json")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(`{"theme":"dark","bigNumber":12345678901234567890,"mcpServers":{"files":{"command":"npx","args":["x"]}}}`), 0o600)
	t.Setenv("HALYARD_CLAUDE_DESKTOP_CONFIG", p)
	res, err := WriteClaudeDesktop("hm_key", d)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	for _, want := range []string{`"theme": "dark"`, `12345678901234567890`, `"files"`, `"halyard"`, `mcp-bridge`, `hm_key`} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	bk, _ := os.ReadFile(res.Backup)
	if !strings.Contains(string(bk), `"theme":"dark"`) {
		t.Fatalf("backup is not the file as it was: %s", bk)
	}
	// a file that is not JSON is left alone
	os.WriteFile(p, []byte("{not json"), 0o600)
	if _, err := WriteClaudeDesktop("hm_key", d); err == nil {
		t.Fatal("wrote over a file it could not read")
	}
	if b, _ := os.ReadFile(p); string(b) != "{not json" {
		t.Fatal("changed a file it could not read")
	}
}

func TestGrokKeepsOtherLinesAndReplacesItsOwnTable(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, ".grok", "config.toml")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("# mine\nmodel = \"x\"\n\n[mcp_servers.other]\ncommand = \"o\"\n\n[mcp_servers.halyard]\ncommand = 'old'\n\n[tail]\nk = 1\n"), 0o600)
	t.Setenv("HALYARD_GROK_CONFIG", p)
	if _, err := WriteGrok("hm_new", d); err != nil {
		t.Fatal(err)
	}
	got := string(mustRead(t, p))
	for _, want := range []string{"# mine", `model = "x"`, "[mcp_servers.other]", "[tail]", "k = 1", "hm_new"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "'old'") || strings.Count(got, "[mcp_servers.halyard]") != 1 {
		t.Fatalf("the old table was not replaced:\n%s", got)
	}
}

func mustRead(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
