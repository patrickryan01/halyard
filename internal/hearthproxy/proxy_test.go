package hearthproxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A Hearth that answers the way its page does: it refuses framing, wants the token, and checks a write came from its own origin.
func hearth() *httptest.Server {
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
		io.WriteString(w, "page "+r.URL.Path)
	}))
}

func TestTheFrameCarriesTheTokenAndFramesTheEditor(t *testing.T) {
	h := hearth()
	defer h.Close()
	f, err := New(h.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	// no secret, no page
	w := httptest.NewRecorder()
	f.Open(w, httptest.NewRequest("GET", Prefix+"/write/1", nil))
	if w.Code != 401 {
		t.Errorf("no secret: %d, want 401", w.Code)
	}
	// the first load
	w = httptest.NewRecorder()
	f.Open(w, httptest.NewRequest("GET", f.URL("/write/1"), nil))
	if w.Code != 200 || w.Body.String() != "page /write/1" {
		t.Fatalf("first load: %d %q", w.Code, w.Body.String())
	}
	hd := w.Header()
	if hd.Get("X-Frame-Options") != "" || strings.Contains(hd.Get("Content-Security-Policy"), "'none'") || !strings.Contains(hd.Get("Content-Security-Policy"), "img-src 'self'") || !strings.Contains(hd.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Errorf("framing headers: %v", hd)
	}
	cs := w.Result().Cookies()
	if len(cs) != 1 || cs[0].Name != cookieName {
		t.Fatalf("cookies %v: the door's own only, never Hearth's", cs)
	}
	// what the frame asks next
	r := httptest.NewRequest("POST", "/collab/1/ops", nil)
	if f.Holds(r) {
		t.Errorf("a request with no cookie is not the frame")
	}
	r.AddCookie(cs[0])
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if !f.Holds(r) {
		t.Fatalf("the frame's own cookie is refused")
	}
	w = httptest.NewRecorder()
	f.Serve(w, r)
	if w.Code != 200 {
		t.Errorf("a write from the editor page: %d (the door speaks for the page)", w.Code)
	}
}
