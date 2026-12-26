package microsoft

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

// fakeGraph is a Graph with one Inbox of n messages, older than a year, that serves its change feed 50 a page.
func fakeGraph(n int) *httptest.Server {
	var srv *httptest.Server
	msg := func(i int) string {
		return fmt.Sprintf(`{"id":"m%d","conversationId":"c%d","subject":"msg %d","receivedDateTime":"2019-01-01T00:00:00Z","isRead":true,"parentFolderId":"F1","hasAttachments":false,"from":{"emailAddress":{"name":"A","address":"a@x.test"}},"body":{"contentType":"text","content":"hi"}}`, i, i, i)
	}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case path == "/me/mailFolders/inbox":
			fmt.Fprint(w, `{"id":"F1","displayName":"Inbox"}`)
		case strings.HasPrefix(path, "/me/mailFolders/") && !strings.Contains(strings.TrimPrefix(path, "/me/mailFolders/"), "/") && path != "/me/mailFolders/F1":
			http.Error(w, "{}", 404)
		case path == "/me/mailFolders":
			fmt.Fprint(w, `{"value":[{"id":"F1","displayName":"Inbox","childFolderCount":0}]}`)
		case path == "/me/mailFolders/F1":
			fmt.Fprintf(w, `{"totalItemCount":%d}`, n)
		case path == "/me/mailFolders/F1/messages":
			var vs []string
			for i := 0; i < 50 && i < n; i++ {
				vs = append(vs, msg(i))
			}
			fmt.Fprintf(w, `{"value":[%s]}`, strings.Join(vs, ","))
		case path == "/me/mailFolders/F1/messages/delta":
			if r.URL.Query().Get("$filter") != "" {
				t := http.StatusBadRequest
				http.Error(w, "the change feed is not filtered by age", t)
				return
			}
			skip, _ := strconv.Atoi(r.URL.Query().Get("$skiptoken"))
			end := skip + 50
			var vs []string
			for i := skip; i < end && i < n; i++ {
				vs = append(vs, msg(i))
			}
			if end < n {
				fmt.Fprintf(w, `{"value":[%s],"@odata.nextLink":"%s/me/mailFolders/F1/messages/delta?$skiptoken=%d"}`, strings.Join(vs, ","), srv.URL, end)
			} else {
				fmt.Fprintf(w, `{"value":[%s],"@odata.deltaLink":"%s/me/mailFolders/F1/messages/delta?$deltatoken=d1"}`, strings.Join(vs, ","), srv.URL)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	return srv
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

// A first sync reads the whole history of a folder, mail older than a year included, a page at a time, newest page first,
// and resumes from its checkpoint after a stop. When it is done the folder keeps a change feed over everything.
func TestFirstSyncLoadsAllHistoryAndResumes(t *testing.T) {
	srv := fakeGraph(230)
	defer srv.Close()
	p := NewWithSource(mailtypes.Account{ID: "o", Settings: map[string]string{"api_base": srv.URL}}, tok{})
	c := &collector{stopAt: 4}
	if _, err := p.Sync(plugin.WithSink(context.Background(), c), ""); err == nil {
		t.Fatal("the sink stopped the sync")
	}
	cp := ""
	for _, b := range c.batches {
		if b.Checkpoint != "" {
			cp = b.Checkpoint
		}
	}
	if !strings.Contains(cp, `"n"`) {
		t.Fatalf("no place to resume from in %q", cp)
	}
	c2 := &collector{}
	res, err := p.Sync(plugin.WithSink(context.Background(), c2), cp)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range []*collector{c, c2} {
		for _, b := range c.batches {
			for _, m := range b.Change.Upsert {
				got[m.RemoteID] = true
			}
		}
	}
	if len(got) != 230 {
		t.Fatalf("%d of 230 messages came in", len(got))
	}
	if !strings.Contains(res.State, "deltatoken=d1") || strings.Contains(res.State, `"n":{"F1"`) {
		t.Fatalf("final state %q", res.State)
	}
	// the next sync is only a change check: nothing streams, nothing is marked as history
	c3 := &collector{}
	res, err = p.Sync(plugin.WithSink(context.Background(), c3), res.State)
	if err != nil || len(c3.batches) != 0 || res.Backfilled {
		t.Fatalf("a follow-up sync streamed %d batches (backfilled %v, err %v)", len(c3.batches), res.Backfilled, err)
	}
}
