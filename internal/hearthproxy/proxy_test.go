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
