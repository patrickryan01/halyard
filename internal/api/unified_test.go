package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The unified results come from the company's own apps. Whether to show them is decided here, from what Hearth says about the token, so a
// person who is not Fireball staff gets nothing back even when they ask the route directly.
func TestUnifiedSearchIsStaffOnlyAndHeldByTheCore(t *testing.T) {
	staff := false
	asked := 0
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/whoami":
			fmt.Fprintf(w, `{"principal_id":"p","name":"Pat","org_id":"o","staff":%v}`, staff)
		case "/search/unified":
			asked++
			fmt.Fprint(w, `{"events":[{"source":"docs","groups":[{"key":"docs","label":"Documents","system":"hearth","items":[{"id":"1","title":"<mark>plan</mark>","href":"/documents/1","app":"hearth"}]}]}]}`)
		}
	}))
	defer h.Close()
	s, st := newServer(t)
	_ = st.SetSetting(hearthURLKey, h.URL)
	if err := s.Eng.Sec.Put(hearthTokenKey, []byte("tok")); err != nil {
		t.Fatal(err)
	}
	get := func() (int, []any) {
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/api/hearth/unified?q=plan", nil))
		var out struct {
			Groups []any `json:"groups"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		return rr.Code, out.Groups
	}
	if code, g := get(); code != 200 || len(g) != 0 || asked != 0 {
		t.Fatalf("not staff: code %d groups %v, Hearth searched %d times", code, g, asked)
	}
	staff = true
	if code, g := get(); code != 200 || len(g) != 1 || asked != 1 {
		t.Fatalf("staff: code %d groups %v, Hearth searched %d times", code, g, asked)
	}
}
