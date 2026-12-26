package e2e

// A first sync of a big mailbox against the lab server: mail has to reach the cache while the pass runs, newest first,
// every folder has to come in, and nothing may be cut off by a cap. MAIL_LAB_BIG_N sets the size (default 12000);
// MAIL_LAB_HOST and MAIL_LAB_IMAP_PORT point at the lab (lab/stalwart.sh).

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/patrickryan01/halyard/internal/mailtypes"
)

func seedBig(t *testing.T, host, port, user, pass string, n, folders int) {
	t.Helper()
	dial := func() *imapclient.Client {
		c, err := imapclient.DialTLS(host+":"+port, &imapclient.Options{TLSConfig: insecureTLS()})
		if err != nil {
			t.Error(err)
			return nil
		}
		if err := c.Login(user, pass).Wait(); err != nil {
			t.Error(err)
			c.Close()
			return nil
		}
		return c
	}
	c := dial()
	if c == nil {
		t.FailNow()
	}
	names := []string{"INBOX"}
	for i := 1; i <= folders; i++ {
		names = append(names, fmt.Sprintf("Projects/P%02d", i))
	}
	have := map[string]int{}
	for _, nm := range names {
		if d, err := c.Status(nm, &imap.StatusOptions{NumMessages: true}).Wait(); err == nil && d.NumMessages != nil {
			have[nm] = int(*d.NumMessages)
		} else if nm != "INBOX" {
			if err := c.Create(nm, nil).Wait(); err != nil {
				t.Fatal(err)
			}
		}
	}
	c.Close()
	inbox := n / 2
	per := (n - inbox) / folders
	want := map[string]int{"INBOX": inbox}
	for _, nm := range names[1:] {
		want[nm] = per
	}
	base := time.Now().Add(-24 * time.Hour * 400)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for _, nm := range names {
		wg.Add(1)
		sem <- struct{}{}
		go func(nm string) {
			defer wg.Done()
			defer func() { <-sem }()
			c := dial()
			if c == nil {
				return
			}
			defer c.Close()
			for i := have[nm]; i < want[nm]; i++ {
				when := base.Add(time.Duration(i) * 30 * time.Minute)
				body := fmt.Sprintf("From: Sender %d <s%d@lab.test>\r\nTo: %s@lab.test\r\nSubject: bulk %s #%05d\r\nDate: %s\r\nMessage-ID: <bulk-%s-%d@lab.test>\r\n\r\nbody of message %d in %s\r\n",
					i%97, i%97, user, strings.ReplaceAll(nm, "/", "-"), i, when.Format(time.RFC1123Z), strings.ReplaceAll(nm, "/", "-"), i, i, nm)
				cmd := c.Append(nm, int64(len(body)), &imap.AppendOptions{Time: when})
				if _, err := cmd.Write([]byte(body)); err != nil {
					t.Error(err)
					return
				}
				if err := cmd.Close(); err != nil {
					t.Error(err)
					return
				}
				if _, err := cmd.Wait(); err != nil {
					t.Error(err)
					return
				}
			}
		}(nm)
	}
	wg.Wait()
	if t.Failed() {
		t.FailNow()
	}
}

func TestBigMailboxFirstSync(t *testing.T)     { bigMailbox(t, mailtypes.KindIMAP) }
func TestBigMailboxFirstSyncJMAP(t *testing.T) { bigMailbox(t, mailtypes.KindJMAP) }
func TestBigMailboxFirstSyncPOP3(t *testing.T) { bigMailbox(t, mailtypes.KindPOP3) }

func bigMailbox(t *testing.T, kind string) {
	host := labHost(t)
	port := os.Getenv("MAIL_LAB_IMAP_PORT")
	if port == "" {
		port = "18993"
	}
	n := 12000
	if v, err := strconv.Atoi(os.Getenv("MAIL_LAB_BIG_N")); err == nil && v > 0 {
		n = v
	}
	const folders = 30
	seedBig(t, host, port, "bob", "labpass-bob", n, folders)
	if os.Getenv("MAIL_LAB_SEED_ONLY") != "" {
		return
	}
	e, st := newEngine(t)
	set := imapSettings(host)
	set["imap_port"] = port
	want, wantFolders := n, folders+1
	switch kind {
	case mailtypes.KindJMAP:
		set = jmapSettings(host)
		set["jmap_url"] = "https://" + host + ":" + os.Getenv("MAIL_LAB_JMAP_PORT")
	case mailtypes.KindPOP3:
		set = map[string]string{"pop3_host": host, "pop3_port": os.Getenv("MAIL_LAB_POP3_PORT"), "pop3_security": "ssl", "smtp_host": host, "smtp_port": "28465", "smtp_security": "ssl", "insecure_skip_verify": "true"}
		want, wantFolders = n/2, 4 // POP3 has one mailbox, the Inbox, and the four folders every POP3 account shows
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	t0 := time.Now()
	a, err := e.AddAccount(ctx, mailtypes.Account{Kind: kind, Email: "bob@lab.test", Settings: set}, []byte("labpass-bob"))
	if err != nil {
		t.Fatal(err)
	}
	total := func() (msgs, fs int) {
		f, _ := st.Folders(a.ID)
		for _, x := range f {
			msgs += x.Total
		}
		return msgs, len(f)
	}
	var first time.Duration
	var sawProgress bool
	var peak int
	wait := 18 * time.Minute
	if v, err := time.ParseDuration(os.Getenv("MAIL_LAB_WAIT")); err == nil {
		wait = v
	}
	for {
		m, _ := total()
		if m > 0 && first == 0 {
			first = time.Since(t0)
		}
		// read through JSON so the same test measures a build that has no progress field
		var ss struct {
			Accounts []struct {
				Progress *struct{ Messages int } `json:"progress"`
			} `json:"accounts"`
		}
		raw, _ := json.Marshal(e.SyncStatus())
		_ = json.Unmarshal(raw, &ss)
		for _, as := range ss.Accounts {
			if as.Progress != nil && as.Progress.Messages > 0 {
				sawProgress = true
				if as.Progress.Messages > peak {
					peak = as.Progress.Messages
				}
			}
		}
		acct, _ := st.Account(a.ID)
		if m >= want && !acct.LastSync.IsZero() && !e.SyncStatus().Running {
			break
		}
		if time.Since(t0) > wait {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	m, fs := total()
	t.Logf("RESULT %s: first message after %v, all done after %v; %d of %d messages in the cache; %d folders (server has %d); progress reported=%v peak=%d", kind, first.Round(time.Millisecond), time.Since(t0).Round(time.Millisecond), m, want, fs, wantFolders, sawProgress, peak)
	if m < want {
		t.Fatalf("only %d of %d messages came in", m, want)
	}
	if fs < wantFolders {
		t.Fatalf("only %d of %d folders came in", fs, wantFolders)
	}
}

func insecureTLS() *tls.Config { return &tls.Config{InsecureSkipVerify: true} }
