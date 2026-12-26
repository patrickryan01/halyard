package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Signing in to Hearth with Vord: Hearth names the realm, the "browser" goes to Vord and comes back to the loopback callback with a code,
// the code is traded for tokens, the session is kept in the secret store (not a setting a web view could lose), and Hearth is then asked
// who the person is with the access token. A token that has run out is refreshed with the kept refresh token, and the person is not asked again.
func TestVordSignInIsKeptInTheSecretStoreAndRefreshes(t *testing.T) {
	var issued, refreshed int
	var vord *httptest.Server
	vord = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/auth"):
			q := r.URL.Query()
			if q.Get("client_id") != "halyard" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
				http.Error(w, "bad request", 400)
				return
			}
			http.Redirect(w, r, q.Get("redirect_uri")+"?code=c1&state="+url.QueryEscape(q.Get("state")), 302)
		case strings.HasSuffix(r.URL.Path, "/token"):
			_ = r.ParseForm()
			var body string
			switch r.Form.Get("grant_type") {
			case "authorization_code":
				if r.Form.Get("code") != "c1" || r.Form.Get("code_verifier") == "" {
					http.Error(w, `{"error":"invalid_grant"}`, 400)
					return
				}
				issued++
				body = `{"access_token":"at1","refresh_token":"rt1","expires_in":61}`
			case "refresh_token":
				if r.Form.Get("refresh_token") != "rt1" {
					http.Error(w, `{"error":"invalid_grant"}`, 400)
					return
				}
				refreshed++
				body = `{"access_token":"at2","expires_in":300}`
			}
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, body)
		}
	}))
	defer vord.Close()
	var sawBearer []string
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/halyard/config":
			fmt.Fprintf(w, `{"issuer":%q,"client_id":"halyard"}`, vord.URL+"/realms/embernet")
		case "/api/v1/whoami":
			sawBearer = append(sawBearer, r.Header.Get("Authorization"))
			io.WriteString(w, `{"principal_id":"p","name":"Pat","org_id":"o","staff":true}`)
		}
	}))
	defer h.Close()
	s, st := newServer(t)
	call := func(method, path, body string) map[string]any {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		s.Handler().ServeHTTP(rr, req)
		var out map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		if rr.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, rr.Code, rr.Body.String())
		}
		return out
	}
	// the vord page URL points at our fake: Vord's real paths end in /protocol/openid-connect/auth and /token
	started := call("POST", "/api/hearth/vord/start", fmt.Sprintf(`{"url":%q}`, h.URL))
	id, authURL := started["id"].(string), started["url"].(string)
	if !strings.Contains(authURL, "/realms/embernet/protocol/openid-connect/auth") {
		t.Fatalf("sign-in address %q", authURL)
	}
	done := make(chan map[string]any, 1)
	go func() { done <- call("GET", "/api/hearth/vord/wait?id="+url.QueryEscape(id), "") }()
	// the person's browser: go to Vord, follow the redirect back to the loopback callback
	c := &http.Client{Timeout: 10 * time.Second}
	res, err := c.Get(authURL)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("the browser leg: %v %v", res, err)
	}
	got := <-done
	if got["connected"] != true || got["name"] != "Pat" || got["staff"] != true {
		t.Fatalf("signed in as %v", got)
	}
	if len(sawBearer) == 0 || sawBearer[0] != "Bearer at1" {
		t.Fatalf("Hearth saw %v, want the Vord access token", sawBearer)
	}
	if _, err := s.Eng.Sec.Get(hearthVordKey); err != nil {
		t.Fatalf("the session is not in the secret store: %v", err)
	}
	if _, err := s.Eng.Sec.Get(hearthTokenKey); err == nil {
		t.Fatal("a pasted token is still kept beside the Vord sign-in")
	}
	// the access token ran out (expires_in 61, valid only while more than a minute is left): the next call refreshes with the kept refresh token, with no new sign-in
	time.Sleep(2 * time.Second)
	s.mu.Lock()
	s.vord = nil // as after a restart: only the secret store and the settings remain
	s.mu.Unlock()
	if st := call("GET", "/api/hearth/status", ""); st["connected"] != true {
		t.Fatalf("after a restart: %v", st)
	}
	if refreshed != 1 || issued != 1 || sawBearer[len(sawBearer)-1] != "Bearer at2" {
		t.Fatalf("issued %d refreshed %d bearers %v", issued, refreshed, sawBearer)
	}
	_ = st
}
