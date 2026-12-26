package engine

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/plugin"
	"github.com/patrickryan01/halyard/internal/secret"
	"github.com/patrickryan01/halyard/internal/store"
)

// pager is a provider with a long first sync: it hands the engine one page at a time through plugin.Emit and waits for the
// test between pages, so the test can look at the cache while the pass is still running. failAt makes the pass die after
// that many pages, to prove the checkpoint is kept and used.
type pager struct {
	scripted
	pages  int
	gate   chan struct{}
	failAt int
	mu3    sync.Mutex
	seen   []string // the states Sync was called with
}

func (g *pager) Sync(ctx context.Context, state string) (plugin.SyncResult, error) {
	g.mu3.Lock()
	g.seen = append(g.seen, state)
	g.mu3.Unlock()
	var res plugin.SyncResult
	start := 0
	if state != "" && state != "done" {
		fmt.Sscanf(state, "page%d", &start)
	}
	fs := []mailtypes.Folder{{RemoteID: "INBOX", Name: "Inbox", Role: mailtypes.RoleInbox}}
	if err := plugin.Emit(ctx, &res, plugin.Batch{Backfill: true, Change: mailtypes.Change{Folders: fs}, Full: start == 0, Progress: plugin.Progress{FoldersTotal: 1}}); err != nil {
		return res, err
	}
	for p := start; p < g.pages; p++ {
		if g.failAt > 0 && p == g.failAt {
			g.failAt = 0
			return res, errors.New("the link dropped")
		}
		if g.gate != nil {
			select {
			case <-g.gate:
			case <-ctx.Done():
				return res, ctx.Err()
			}
		}
		var ms []mailtypes.Message
		for i := 0; i < 10; i++ {
			// unread, in the inbox, from someone else: a backfill must still raise no new mail event for it
			ms = append(ms, mailtypes.Message{AccountID: "a1", RemoteID: fmt.Sprintf("m%d-%d", p, i), Subject: "old", From: mailtypes.Address{Email: "bob@x.test"}, Date: time.Now().Add(-time.Duration(p*10+i) * time.Hour), Folders: []string{"INBOX"}})
		}
		cp := fmt.Sprintf("page%d", p+1)
		if p+1 == g.pages {
			cp = "done"
		}
		if err := plugin.Emit(ctx, &res, plugin.Batch{Backfill: true, Change: mailtypes.Change{Upsert: ms}, Full: false, Checkpoint: cp, Progress: plugin.Progress{Folder: "Inbox", FoldersTotal: 1, Messages: (p + 1) * 10, MessagesTotal: g.pages * 10}}); err != nil {
			return res, err
		}
	}
	res.State = "done"
	return res, nil
}

func total(t *testing.T, st *store.Store, id string) int {
	t.Helper()
	fs, err := st.Folders(id)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range fs {
		n += f.Total
	}
	return n
}

// A first sync of a big mailbox puts each page in the cache as it arrives, reports how far it has got, raises no new mail
// events for history, and after a failure resumes from the last checkpoint instead of starting over.
func TestBackfillStreamsAndResumes(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	prov := &pager{pages: 5, gate: make(chan struct{}), failAt: 3}
	e := New(st, &secret.Store{Dir: t.TempDir(), NoKeyring: true})
	e.Factory = func(a mailtypes.Account, _ plugin.Secrets) (plugin.Provider, error) { return prov, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	ch, unsub := e.Subscribe()
	defer unsub()
	if _, err := e.AddAccount(ctx, mailtypes.Account{ID: "a1", Kind: "imap", Email: "me@x.test"}, []byte("pw")); err != nil {
		t.Fatal(err)
	}
	prov.gate <- struct{}{} // page one
	// page one is in the cache while the sync is still running, with its progress showing
	waitUntil(t, "the first page in the cache", func() bool { return total(t, st, "a1") == 10 })
	var seen plugin.Progress
	waitUntil(t, "progress while syncing", func() bool {
		for _, a := range e.SyncStatus().Accounts {
			if a.Syncing && a.Progress != nil && a.Progress.Messages >= 10 {
				seen = *a.Progress
				return true
			}
		}
		return false
	})
	if seen.MessagesTotal != 50 || seen.Folder != "Inbox" {
		t.Fatalf("progress %+v", seen)
	}
	acct, _ := st.Account("a1")
	if acct.SyncState != "page1" {
		t.Fatalf("the checkpoint after page one is %q", acct.SyncState)
	}
	// let pages two and three through: the third is where the link drops
	prov.gate <- struct{}{}
	prov.gate <- struct{}{}
	waitUntil(t, "pages two and three stored", func() bool { return total(t, st, "a1") >= 30 })
	waitUntil(t, "a retry from the checkpoint", func() bool {
		prov.mu3.Lock()
		defer prov.mu3.Unlock()
		for _, s := range prov.seen[1:] {
			if s == "page2" || s == "page3" {
				return true
			}
		}
		return false
	})
	for i := 0; i < 5; i++ {
		select {
		case prov.gate <- struct{}{}:
		case <-time.After(3 * time.Second):
		}
	}
	waitUntil(t, "all five pages", func() bool { return total(t, st, "a1") == 50 })
	waitUntil(t, "the sync to end", func() bool { return !e.SyncStatus().Running })
	if acct, _ = st.Account("a1"); acct.SyncState != "done" {
		t.Fatalf("final state %q", acct.SyncState)
	}
	for _, a := range e.SyncStatus().Accounts {
		if a.Progress != nil {
			t.Fatalf("progress still shown after the sync ended: %+v", a.Progress)
		}
	}
	for {
		select {
		case ev := <-ch:
			if ev.Type == "new" {
				t.Fatalf("history raised a new mail event: %+v", ev)
			}
			continue
		default:
		}
		break
	}
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	end := time.Now().Add(15 * time.Second)
	for !ok() {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
