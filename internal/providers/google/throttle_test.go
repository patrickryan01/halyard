package google

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/plugin"
)

type noteCollector struct {
	collector
	nmu   sync.Mutex
	notes []string
}

func (c *noteCollector) Note(note string, secs int) {
	c.nmu.Lock()
	c.notes = append(c.notes, fmt.Sprintf("%s/%d", note, secs))
	c.nmu.Unlock()
}

// Gmail answers a burst of requests in the middle of a big first sync with 403 userRateLimitExceeded, the way it throttles a user who
// fetches too fast, and for a while one of every few requests with a 500. The sync waits, says why, and still brings in every message:
// it neither stops at the page where the throttle began nor loses the messages of that page that did come.
func TestFirstSyncWaitsOutAThrottleAndSaysWhy(t *testing.T) {
	const n = 1234
	var calls atomic.Int64
	inner := gmail(n)
	defer inner.Close()
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/messages/m") {
			c := calls.Add(1)
			switch {
			case c >= 510 && c < 560:
				w.Header().Set("Retry-After", "1")
				http.Error(w, `{"error":{"code":403,"message":"User-rate limit exceeded.  Retry after 2026-12-26T04:30:00.000Z","errors":[{"reason":"userRateLimitExceeded"}]}}`, 403)
				return
			case c >= 700 && c < 730 && c%3 == 0:
				http.Error(w, `{"error":{"code":500,"message":"Backend Error"}}`, 500)
				return
			}
		}
		r2, _ := http.NewRequest(r.Method, inner.URL+r.URL.RequestURI(), r.Body)
		resp, err := http.DefaultClient.Do(r2)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		var b [4096]byte
		for {
			k, err := resp.Body.Read(b[:])
			w.Write(b[:k])
			if err != nil {
				break
			}
		}
	}))
	defer front.Close()
	p := NewWithSource(mailtypes.Account{ID: "g", Settings: map[string]string{"api_base": front.URL + "/gmail/v1/users/me"}}, tok{})
	c := &noteCollector{}
	if _, err := p.Sync(plugin.WithSink(context.Background(), c), ""); err != nil {
		t.Fatalf("the sync stopped: %v", err)
	}
	got := map[string]bool{}
	for _, b := range c.batches {
		for _, m := range b.Change.Upsert {
			got[m.RemoteID] = true
		}
	}
	if len(got) != n {
		t.Fatalf("%d of %d messages came in", len(got), n)
	}
	if len(c.notes) == 0 || !strings.HasPrefix(c.notes[0], "slow/") {
		t.Fatalf("the window was never told why the sync waited: %v", c.notes)
	}
	t.Logf("%d messages in, waits shown to the person: %v", len(got), c.notes[:min(len(c.notes), 4)])
}
