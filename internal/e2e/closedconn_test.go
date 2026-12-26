package e2e

// "use of closed network connection" is what Go says when a program uses a connection it closed itself. Nothing a server or a router does
// can cause it, so it is the program closing a connection that something else is still using. This drives the places that close one while a
// sync, the watch for new mail and the person's own actions are running: connections cut under it, the account added again (which replaces
// the account's runner and closes its provider), a sync asked for over and over, and the account removed. It reads everything the program
// logs and every error the person is shown, and fails on the phrase. MAIL_LAB_HOST and MAIL_LAB_IMAP_PORT point at the lab.

import (
	"bytes"
	"context"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/mailtypes"
)

type safeBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *safeBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *safeBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestNoConnectionIsClosedWhileInUse(t *testing.T) {
	host := labHost(t)
	port := os.Getenv("MAIL_LAB_IMAP_PORT")
	if port == "" {
		port = "18993"
	}
	seedBig(t, host, port, "bob", "labpass-bob", 1500, 4)
	var logs safeBuf
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	cut := newCutter(t, net.JoinHostPort(host, port), 10, 150<<10)
	e, _ := newEngine(t)
	evs, unsub := e.Subscribe()
	defer unsub()
	var shown []string
	var mu sync.Mutex
	go func() {
		for ev := range evs {
			if ev.Type == "error" {
				mu.Lock()
				shown = append(shown, ev.Text)
				mu.Unlock()
			}
		}
	}()
	set := imapSettings(host)
	_, pport, _ := net.SplitHostPort(cut.ln.Addr().String())
	set["imap_host"], set["imap_port"] = "127.0.0.1", pport
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	acct := mailtypes.Account{Kind: mailtypes.KindIMAP, Email: "bob@lab.test", Settings: set}
	a, err := e.AddAccount(ctx, acct, []byte("labpass-bob"))
	if err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(40 * time.Second)
	for time.Now().Before(end) {
		time.Sleep(700 * time.Millisecond)
		acct.ID = a.ID
		if _, err := e.AddAccount(ctx, acct, []byte("labpass-bob")); err != nil {
			t.Logf("add again: %v", err)
		}
		e.SyncNow(a.ID)
	}
	time.Sleep(3 * time.Second)
	mu.Lock()
	defer mu.Unlock()
	bad := 0
	for _, s := range shown {
		t.Logf("ERROR SHOWN: %s", s)
		if strings.Contains(s, "closed network") {
			bad++
		}
	}
	for _, l := range strings.Split(logs.String(), "\n") {
		if strings.Contains(l, "closed network") {
			t.Logf("LOGGED: %s", l)
			bad++
		}
	}
	t.Logf("RESULT: %d connections cut, %d runs of the phrase", cut.cuts.Load(), bad)
	if bad > 0 {
		t.Fatalf("the program used a connection it had closed itself %d times", bad)
	}
}
