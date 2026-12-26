package e2e

// An upgrade never drops the Hearth connection that Files and Chat ride on, whether it is a pasted token or a Vord sign-in. This runs the real
// daemon of each earlier release (HALYARD_OLD_BINS, as in upgrade_test.go) against a stand-in Hearth and Vord on loopback: it connects on the old
// build, stops it, starts the build under test (HALYARD_NEW_BIN) on the same data folder and checks the address and sign-in are still there and that
// Files and Chat still answer. The Vord case lets the stand-in hand out an access token that has already expired, so the upgraded build can only
// answer by using the refresh token the old one kept. The secrets live in the owner-only file store here (HALYARD_NO_KEYRING), the same code path
// Linux uses without a keyring; Windows keeps them in Credential Manager, which the Windows proof (secrets/access/halyardkeep-win-proof.sh) reads.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// standIn is a Hearth and the Vord it names, in one server.
type standIn struct {
	*httptest.Server
	mu        sync.Mutex
	refreshes atomic.Int32
	issued    int
}

func newStandIn(t *testing.T) *standIn {
	s := &standIn{}
	mux := http.NewServeMux()
	mux.HandleFunc("/halyard/config", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"issuer": s.URL + "/realms/lab", "client_id": "halyard"})
	})
	good := func(r *http.Request) bool {
		a := r.Header.Get("Authorization")
		return a == "Bearer lab-pasted-token" || strings.HasPrefix(a, "Bearer vord-access-")
	}
	mux.HandleFunc("/api/v1/whoami", func(w http.ResponseWriter, r *http.Request) {
		if !good(r) {
			http.Error(w, "no", 401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"name": "Lab Staff", "staff": true})
	})
	mux.HandleFunc("/api/v1/spaces", func(w http.ResponseWriter, r *http.Request) {
		if !good(r) {
			http.Error(w, "no", 401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"spaces": []map[string]any{{"id": "s1", "name": "Operations"}}})
	})
	mux.HandleFunc("/chat/api/unread", func(w http.ResponseWriter, r *http.Request) {
		if !good(r) {
			http.Error(w, "no", 401)
			return
		}
		json.NewEncoder(w).Encode(map[string]int{"unread": 7})
	})
	mux.HandleFunc("/realms/lab/protocol/openid-connect/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=lab-code&state="+url.QueryEscape(q.Get("state")), 302)
	})
	mux.HandleFunc("/realms/lab/protocol/openid-connect/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.issued++
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			// already expired on arrival: whatever answers after the upgrade has to refresh
			json.NewEncoder(w).Encode(map[string]any{"access_token": "vord-access-1", "refresh_token": "lab-refresh-1", "expires_in": 1})
		case "refresh_token":
			if r.Form.Get("refresh_token") != "lab-refresh-1" {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
				return
			}
			s.refreshes.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"access_token": "vord-access-2", "expires_in": 3600})
		default:
			w.WriteHeader(400)
		}
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func TestUpgradeKeepsTheHearthConnection(t *testing.T) {
	bins := os.Getenv("HALYARD_OLD_BINS")
	newBin := os.Getenv("HALYARD_NEW_BIN")
	if bins == "" || newBin == "" {
		t.Skip("HALYARD_OLD_BINS and HALYARD_NEW_BIN not set")
	}
	for _, spec := range strings.Split(bins, ",") {
		ver, bin, _ := strings.Cut(spec, "=")
		for _, mode := range []string{"token", "vord"} {
			if mode == "vord" && (strings.HasPrefix(ver, "1.0.13") || strings.HasPrefix(ver, "1.0.14") || strings.HasPrefix(ver, "1.0.15")) {
				continue // Vord sign-in first shipped in 1.0.16
			}
			t.Run(ver+"/"+mode, func(t *testing.T) {
				h := newStandIn(t)
				dir := filepath.Join(t.TempDir(), "halyard")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				old := startDaemon(t, bin, dir)
				switch mode {
				case "token":
					if err := old.call("POST", "/api/hearth/connect", map[string]string{"url": h.URL, "token": "lab-pasted-token"}, nil); err != nil {
						old.stop()
						t.Fatal(err)
					}
				case "vord":
					var st struct{ ID, URL string }
					if err := old.call("POST", "/api/hearth/vord/start", map[string]string{"url": h.URL}, &st); err != nil {
						old.stop()
						t.Fatal(err)
					}
					go func() { // the browser: Vord's page redirects back to the program's loopback callback
						if r, err := http.Get(st.URL); err == nil {
							r.Body.Close()
						}
					}()
					if err := old.call("GET", "/api/hearth/vord/wait?id="+url.QueryEscape(st.ID), nil, nil); err != nil {
						old.stop()
						t.Fatal(err)
					}
				}
				time.Sleep(2 * time.Second) // the stand-in's access token has run out by now
				old.stop()

				check := func(d *daemon, what string) {
					t.Helper()
					var s struct {
						Connected bool
						URL       string
						Offline   bool
					}
					if err := d.call("GET", "/api/hearth/status", nil, &s); err != nil {
						t.Fatalf("%s: %v", what, err)
					}
					if !s.Connected || s.Offline || s.URL != h.URL {
						t.Fatalf("%s: the Hearth connection is gone: %+v", what, s)
					}
					var tree []map[string]any
					if err := d.call("GET", "/api/hearth/tree", nil, &tree); err != nil || len(tree) != 1 {
						t.Fatalf("%s: Files does not answer: %v %v", what, err, tree)
					}
					var c struct {
						Connected bool
						Unread    int
					}
					if err := d.call("GET", "/api/hearth/chat", nil, &c); err != nil || !c.Connected || c.Unread != 7 {
						t.Fatalf("%s: Chat does not answer: %v %+v", what, err, c)
					}
				}
				nd := startDaemon(t, newBin, dir)
				check(nd, "after the upgrade")
				nd.stop()
				nd2 := startDaemon(t, newBin, dir)
				defer nd2.stop()
				check(nd2, "after a restart")
				if mode == "vord" && h.refreshes.Load() == 0 {
					t.Fatal("the upgraded build never used the kept refresh token, so the check proved nothing")
				}
				t.Logf("RESULT %s %s: address, sign-in, Files and Chat kept through the upgrade and a restart (refreshes used: %d)", ver, mode, h.refreshes.Load())
			})
		}
	}
}
