package api

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Files on this computer with no Hearth: the folder is added, listed, searched, read, changed in place, and a path out of the folder is refused.
func TestLocalFilesStandalone(t *testing.T) {
	s, _ := newServer(t)
	s.Token = "tok"
	dir := t.TempDir()
	root := filepath.Join(dir, "picked")
	os.MkdirAll(filepath.Join(root, "sub"), 0o755)
	os.WriteFile(filepath.Join(root, "notes.txt"), []byte("one"), 0o644)
	os.WriteFile(filepath.Join(dir, "outside.txt"), []byte("secret"), 0o600)
	do := func(method, p, body string) (int, string) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(method, p, strings.NewReader(body))
		req.Host = "127.0.0.1:1"
		req.Header.Set("X-Token", "tok")
		s.Handler().ServeHTTP(rr, req)
		return rr.Code, rr.Body.String()
	}
	code, b := do("POST", "/api/files/roots/add", `{"path":`+jsonq(root)+`}`)
	if code != 200 {
		t.Fatalf("add: %d %s", code, b)
	}
	var r struct{ ID string }
	_ = json.Unmarshal([]byte(b), &r)
	q := func(path string) string { return "root=" + r.ID + "&path=" + url.QueryEscape(path) }
	if code, b = do("GET", "/api/files/list?"+q(""), ""); code != 200 || !strings.Contains(b, "notes.txt") || !strings.Contains(b, "sub") {
		t.Fatalf("list: %d %s", code, b)
	}
	if code, b = do("GET", "/api/files/read?"+q("notes.txt"), ""); code != 200 || b != "one" {
		t.Fatalf("read: %d %s", code, b)
	}
	for _, bad := range []string{"../outside.txt", "sub/../../outside.txt", "/etc/passwd"} {
		if code, _ = do("GET", "/api/files/read?"+q(bad), ""); code == 200 {
			t.Fatalf("%q must be refused", bad)
		}
		if code, _ = do("POST", "/api/files/write?"+q(bad), "x"); code == 200 {
			t.Fatalf("write %q must be refused", bad)
		}
	}
	if code, _ = do("POST", "/api/files/write?"+q("notes.txt"), "two"); code != 200 {
		t.Fatal("write in place failed")
	}
	if got, _ := os.ReadFile(filepath.Join(root, "notes.txt")); string(got) != "two" {
		t.Fatalf("not saved in place: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "outside.txt")); string(got) != "secret" {
		t.Fatal("the file outside changed")
	}
	if code, b = do("GET", "/api/files/search?"+q("")+"&q=note", ""); code != 200 || !strings.Contains(b, "notes.txt") {
		t.Fatalf("search: %d %s", code, b)
	}
	// without the token nothing is answered
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/files/read?"+q("notes.txt"), nil)
	req.Host = "127.0.0.1:1"
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 401 {
		t.Fatalf("no token must be refused, got %d", rr.Code)
	}
	// and the daemon refuses a Host that is not loopback, which is what a rebinding page would send
	rr = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/api/files/read?"+q("notes.txt"), nil)
	req.Host = "evil.example"
	req.Header.Set("X-Token", "tok")
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 403 {
		t.Fatalf("a foreign Host must be refused, got %d", rr.Code)
	}
}

func jsonq(s string) string { b, _ := json.Marshal(s); return string(b) }
