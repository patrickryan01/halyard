package store

import (
	"fmt"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/mailtypes"
)

// A big mailbox pages 100 conversations at a time, newest first, with no gap or repeat between pages, the count says how many
// pages there are, and a page does not get slower as the mailbox grows.
func TestBigMailboxPages(t *testing.T) {
	s := open(t)
	const total, perThread = 12600, 3
	var ms []mailtypes.Message
	for i := 0; i < total; i++ {
		ms = append(ms, msg(fmt.Sprint("m", i), fmt.Sprint("t", i/perThread), fmt.Sprint("subject ", i), "body", time.Duration(total-i)*time.Minute, "INBOX"))
		if len(ms) == 500 {
			if err := s.UpsertMessages(ms); err != nil {
				t.Fatal(err)
			}
			ms = nil
		}
	}
	if err := s.UpsertMessages(ms); err != nil {
		t.Fatal(err)
	}
	q := ListQuery{Folder: "role:inbox"}
	n, err := s.CountThreads(q)
	if err != nil || n != total/perThread {
		t.Fatalf("count %d %v, want %d", n, err, total/perThread)
	}
	seen := map[string]bool{}
	var last time.Time
	pages := 0
	var slowest time.Duration
	for off := 0; off < n; off += PageSize {
		q.Offset = off
		t0 := time.Now()
		th, err := s.ListThreads(q)
		if d := time.Since(t0); d > slowest {
			slowest = d
		}
		if err != nil {
			t.Fatal(err)
		}
		want := PageSize
		if n-off < PageSize {
			want = n - off
		}
		if len(th) != want {
			t.Fatalf("page at %d holds %d, want %d", off, len(th), want)
		}
		for _, x := range th {
			if seen[x.ID] {
				t.Fatalf("%s is on two pages", x.ID)
			}
			seen[x.ID] = true
			if !last.IsZero() && x.Date.After(last) {
				t.Fatalf("page at %d is not newest first", off)
			}
			last = x.Date
		}
		pages++
	}
	if len(seen) != n || pages != 42 {
		t.Fatalf("pages cover %d of %d conversations in %d pages", len(seen), n, pages)
	}
	if slowest > 500*time.Millisecond {
		t.Fatalf("slowest page took %v", slowest)
	}
	t.Logf("%d messages, %d conversations, %d pages, slowest page %v", total, n, pages, slowest)
	// one message to a line: every message is on a page
	f := ListQuery{Folder: "role:inbox", Flat: true}
	if c, _ := s.CountThreads(f); c != total {
		t.Fatalf("flat count %d, want %d", c, total)
	}
}
