package mobile

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCoreServesTheDesktopAPI(t *testing.T) {
	c, err := Start(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	req, _ := http.NewRequest("GET", c.URL()+"/api/state", nil)
	req.Header.Set("X-Token", c.Token())
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || !strings.Contains(string(b), `"accounts"`) {
		t.Fatalf("state: %d %s", r.StatusCode, b)
	}
	req.Header.Set("X-Token", "wrong")
	r, _ = http.DefaultClient.Do(req)
	if r.StatusCode != 401 {
		t.Fatalf("a wrong token got %d", r.StatusCode)
	}
	if r2, _ := http.Get(c.URL() + "/"); r2 != nil && r2.StatusCode == 200 {
		t.Fatal("the phone core must not serve a web front end")
	}
}
