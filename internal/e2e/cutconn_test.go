package e2e

// A first sync of a big mailbox holds one connection for minutes, and Gmail (and routers, and a sleeping laptop) drop it. This puts a proxy between
// Halyard and the lab that cuts the first connections that carry a lot of mail, and proves the pass redials, carries on from what it stored and
// finishes with every message and no error. MAIL_LAB_HOST and MAIL_LAB_IMAP_PORT point at the lab (lab/stalwart.sh); MAIL_LAB_CUT_N sets the size.

import (
	"context"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/plugin"
)

// cutter forwards to the lab and cuts the server's side of the first `cuts` connections that carry more than `after` bytes.
type cutter struct {
	ln    net.Listener
	cuts  atomic.Int32
	max   int32
	after int64
}

func newCutter(t *testing.T, target string, max int32, after int64) *cutter {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := &cutter{ln: ln, max: max, after: after}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			cl, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				sv, err := net.Dial("tcp", target)
				if err != nil {
					cl.Close()
					return
				}
				go func() { _, _ = io.Copy(sv, cl); sv.Close() }()
				var n int64
				buf := make([]byte, 32<<10)
				for {
					k, err := sv.Read(buf)
					if k > 0 {
						n += int64(k)
						if n > c.after && c.cuts.Load() < c.max && c.cuts.Add(1) <= c.max {
							cl.Close()
							sv.Close()
							return
						}
						if _, werr := cl.Write(buf[:k]); werr != nil {
							sv.Close()
							return
						}
					}
					if err != nil {
						cl.Close()
						return
					}
				}
			}()
		}
	}()
	return c
}

func TestBigMailboxSurvivesCutConnections(t *testing.T) {
	host := labHost(t)
	port := os.Getenv("MAIL_LAB_IMAP_PORT")
	if port == "" {
		port = "18993"
	}
	n := 3000
	if v, err := strconv.Atoi(os.Getenv("MAIL_LAB_CUT_N")); err == nil && v > 0 {
		n = v
	}
	const folders = 6
	seedBig(t, host, port, "bob", "labpass-bob", n, folders)
	plugin.RedialBase = 50 * time.Millisecond
	t.Cleanup(func() { plugin.RedialBase = time.Second })
	cut := newCutter(t, net.JoinHostPort(host, port), 4, 400<<10)
	e, st := newEngine(t)
	// every error the person is shown while the connections are cut (the account's error banner is fed from these events)
	evs, unsub := e.Subscribe()
	defer unsub()
	var shown []string
	var shownMu sync.Mutex
	go func() {
		for ev := range evs {
			if ev.Type == "error" {
				shownMu.Lock()
				shown = append(shown, ev.Text)
				shownMu.Unlock()
			}
		}
	}()
	set := imapSettings(host)
	_, pport, _ := net.SplitHostPort(cut.ln.Addr().String())
	set["imap_host"], set["imap_port"] = "127.0.0.1", pport
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	a, err := e.AddAccount(ctx, mailtypes.Account{Kind: mailtypes.KindIMAP, Email: "bob@lab.test", Settings: set}, []byte("labpass-bob"))
	if err != nil {
		t.Fatal(err)
	}
	total := func() (msgs int) {
		f, _ := st.Folders(a.ID)
		for _, x := range f {
			msgs += x.Total
		}
		return msgs
	}
	deadline := time.Now().Add(8 * time.Minute)
	for time.Now().Before(deadline) {
		acct, _ := st.Account(a.ID)
		if total() >= n && !acct.LastSync.IsZero() && !e.SyncStatus().Running {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	acct, _ := st.Account(a.ID)
	t.Logf("RESULT: %d of %d messages in the cache; the proxy cut %d connections; last error %q", total(), n, cut.cuts.Load(), acct.LastError)
	shownMu.Lock()
	for _, s := range shown {
		t.Logf("ERROR SHOWN: %s", s)
		if strings.Contains(s, "closed") {
			t.Errorf("the person was shown %q: a connection the program closed itself was still in use", s)
		}
	}
	shownMu.Unlock()
	if cut.cuts.Load() < 2 {
		t.Fatalf("the proxy cut %d connections, the test did not exercise the redial", cut.cuts.Load())
	}
	if total() < n {
		t.Fatalf("only %d of %d messages came in", total(), n)
	}
	if acct.LastError != "" {
		t.Fatalf("the pass ended with an error the person would see: %q", acct.LastError)
	}
}
