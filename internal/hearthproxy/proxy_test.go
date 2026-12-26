package hearthproxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A stand-in that answers the way Hearth's page does: it refuses framing, wants the token, and checks a write came from its own origin.
func hearth(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no token", 401)
			return
		}
		if r.Method == "POST" && r.Header.Get("Sec-Fetch-Site") != "same-origin" {
			http.Error(w, "forged", 403)
			return
		}
		if r.URL.Query().Get("halyard") != "" || r.Header.Get("Cookie") != "" {
			http.Error(w, "leaked", 500)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; img-src 'self'")
		w.Header().Set("Set-Cookie", "hearth_session=x")
		w.Header().Set("Location", "http://"+r.Host+"/write/1")
		io.WriteString(w, "page "+r.URL.Path)
	}))
}

func TestTheDoorCarriesTheTokenAndFramesTheEditor(t *testing.T) {
	h := hearth(t)
	defer h.Close()
	d, err := Open(h.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	if r, _ := c.Get("http://" + d.Addr + "/write/1"); r.StatusCode != 401 {
		t.Errorf("no secret: %d, want 401", r.StatusCode)
	}
	u := d.URL("/write/1")
	r, err := c.Get(u)
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("with the secret: %v %v", r, err)
	}
	if r.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("the frame must send no referrer: %q", r.Header.Get("Referrer-Policy"))
	}
	if r2, _ := c.Get(u); r2.StatusCode != 401 {
		t.Errorf("a ticket opened twice: %d, want 401", r2.StatusCode)
	}
	b, _ := io.ReadAll(r.Body)
	if string(b) != "page /write/1" {
		t.Errorf("body %q", b)
	}
	if r.Header.Get("X-Frame-Options") != "" || !strings.Contains(r.Header.Get("Content-Security-Policy"), "frame-ancestors wails://wails http://wails.localhost;") || strings.Contains(r.Header.Get("Content-Security-Policy"), "*") || !strings.Contains(r.Header.Get("Content-Security-Policy"), "img-src 'self'") {
		t.Errorf("framing headers: %v", r.Header)
	}
	if r.Header.Get("Location") != "http://"+strings.TrimPrefix(h.URL, "http://")+"/write/1" && !strings.HasPrefix(r.Header.Get("Location"), "/") {
		t.Errorf("a redirect must stay on the door: %q", r.Header.Get("Location"))
	}
	if len(r.Cookies()) != 0 {
		t.Fatalf("cookies %v: the door sets none, and Hearth's never reach the page", r.Cookies())
	}
	req, _ := http.NewRequest("POST", "http://"+d.Addr+"/collab/1/ops", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if r, _ := c.Do(req); r.StatusCode != 401 {
		t.Errorf("a write from another site: %d, want 401", r.StatusCode)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if r, _ := c.Do(req); r.StatusCode != 200 {
		t.Errorf("a write from the editor page: %d (the door speaks for the page)", r.StatusCode)
	}
	req.Host = "evil.test"
	if r, _ := c.Do(req); r.StatusCode != 200 && r.StatusCode != 403 {
		t.Errorf("odd host %d", r.StatusCode)
	}
}

// Hearth opens the chat on the last conversation with a redirect. The browser follows it as a request from another site, so the door puts
// a ticket of its own on the redirect, and keeps the embed flag the frame was opened with.
func TestTheRedirectOfAnOpeningRequestCarriesItsOwnTicket(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chat" {
			w.Header().Set("Location", "/chat/abc")
			w.WriteHeader(303)
			return
		}
		io.WriteString(w, "page "+r.URL.Path+"?"+r.URL.RawQuery)
	}))
	defer h.Close()
	d, err := Open(h.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(d.URL("/chat"))
	if err != nil || r.StatusCode != 303 {
		t.Fatalf("%v %v", r, err)
	}
	loc := r.Header.Get("Location")
	if !strings.HasPrefix(loc, "/chat/abc?") || !strings.Contains(loc, "embed=1") || !strings.Contains(loc, "halyard=") {
		t.Fatalf("redirect %q", loc)
	}
	r2, err := c.Get("http://" + d.Addr + loc)
	if err != nil || r2.StatusCode != 200 {
		t.Fatalf("following the redirect: %v %v", r2, err)
	}
	b, _ := io.ReadAll(r2.Body)
	if string(b) != "page /chat/abc?embed=1" {
		t.Errorf("the ticket must not reach Hearth: %q", b)
	}
	// a redirect on a request that opened nothing is left as Hearth sent it
	req, _ := http.NewRequest("GET", "http://"+d.Addr+"/chat", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	r3, _ := c.Do(req)
	if r3.Header.Get("Location") != "/chat/abc" {
		t.Errorf("a later redirect: %q", r3.Header.Get("Location"))
	}
}
