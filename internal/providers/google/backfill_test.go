package google

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/plugin"
)

type tok struct{}

func (tok) Token(context.Context) (string, error) { return "t", nil }

// gmail is a Gmail API with n messages, newest first, that serves 100 a page like the real one.
func gmail(n int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/gmail/v1/users/me")
		switch {
		case path == "/labels":
			fmt.Fprint(w, `{"labels":[{"id":"INBOX","name":"INBOX","type":"system"},{"id":"Label_1","name":"Clients","type":"user"}]}`)
		case path == "/profile":
			fmt.Fprintf(w, `{"historyId":"900","messagesTotal":%d}`, n)
		case path == "/messages":
			start := 0
			if p := r.URL.Query().Get("pageToken"); p != "" {
				start, _ = strconv.Atoi(p)
			}
			max, _ := strconv.Atoi(r.URL.Query().Get("maxResults"))
			end := start + max
			next := strconv.Itoa(end)
			if end >= n {
				end, next = n, ""
			}
			var ids []string
			for i := start; i < end; i++ {
				ids = append(ids, fmt.Sprintf(`{"id":"m%d"}`, i))
			}
			fmt.Fprintf(w, `{"messages":[%s],"nextPageToken":%q}`, strings.Join(ids, ","), next)
		case strings.HasPrefix(path, "/messages/"):
			i, _ := strconv.Atoi(strings.TrimPrefix(path, "/messages/m"))
			fmt.Fprintf(w, `{"id":"m%d","threadId":"t%d","labelIds":["INBOX","UNREAD"],"internalDate":"%d","payload":{"mimeType":"text/plain","headers":[{"name":"Subject","value":"msg %d"},{"name":"From","value":"a@x.test"}],"body":{"data":"aGk"}}}`, i, i, 2000000000000-int64(i)*60000, i)
		case path == "/history":
			http.Error(w, `{"error":{"code":404}}`, 404)
		default:
			http.NotFound(w, r)
		}
	}))
}

type collector struct {
	mu      sync.Mutex
	batches []plugin.Batch
	stopAt  int
}

func (c *collector) Flush(b plugin.Batch) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.batches = append(c.batches, b)
	if c.stopAt > 0 && len(c.batches) >= c.stopAt {
		return fmt.Errorf("stopped")
	}
	return nil
}

func (c *collector) stored() (n int, first string) {
	for _, b := range c.batches {
		for _, m := range b.Change.Upsert {
			if n == 0 {
				first = m.RemoteID
			}
			n++
		}
	}
	return
}

// A first sync of a mailbox bigger than the old 1500 message cap brings every message, newest first, a page at a time with
// a checkpoint after each, and a sync stopped part way resumes from the last checkpoint and stores the rest.
func TestFirstSyncStreamsEverythingAndResumes(t *testing.T) {
	srv := gmail(1234)
	defer srv.Close()
	p := NewWithSource(mailtypes.Account{ID: "g", Settings: map[string]string{"api_base": srv.URL + "/gmail/v1/users/me"}}, tok{})
	c := &collector{stopAt: 5}
	ctx := plugin.WithSink(context.Background(), c)
	if _, err := p.Sync(ctx, ""); err == nil {
		t.Fatal("the sink stopped the sync, so it should have failed")
	}
	n, first := c.stored()
	if first != "m0" || n != 400 { // the labels, then four pages of 100 before the sink stopped the fifth batch: newest first
		t.Fatalf("stored %d, first %s", n, first)
	}
	last := c.batches[len(c.batches)-1]
	if !strings.HasPrefix(last.Checkpoint, plugin.BackfillPrefix) {
		t.Fatalf("no checkpoint to resume from: %q", last.Checkpoint)
	}
	// resume from that checkpoint: the rest comes in, and the sync ends on the plain history state
	c2 := &collector{}
	res, err := p.Sync(plugin.WithSink(context.Background(), c2), last.Checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	if res.State != "900" {
		t.Fatalf("final state %q", res.State)
	}
	got := map[string]bool{}
	for _, c := range []*collector{c, c2} {
		for _, b := range c.batches {
			for _, m := range b.Change.Upsert {
				got[m.RemoteID] = true
			}
		}
	}
	if len(got) != 1234 {
		t.Fatalf("%d of 1234 messages came in", len(got))
	}
	lastB := c2.batches[len(c2.batches)-1]
	if lastB.Checkpoint != "900" || lastB.Progress.MessagesTotal != 1234 || lastB.Progress.Messages != 1234 {
		t.Fatalf("last batch %+v", lastB)
	}
	// without a sink (a direct call) the same pass returns everything in the result
	res, err = p.Sync(context.Background(), "")
	if err != nil || len(res.Change.Upsert) != 1234 || res.State != "900" || !res.Full {
		t.Fatalf("direct sync: %d messages, state %q, full %v, err %v", len(res.Change.Upsert), res.State, res.Full, err)
	}
}
