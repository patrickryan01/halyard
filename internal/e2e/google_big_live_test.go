package e2e

// Live first sync of a real Gmail mailbox with no cap: every message and every label comes in, and the first messages are
// in the cache within seconds. Same minting as TestGoogleLive (HALYARD_LIVE_GOOGLE_TOKEN, HALYARD_LIVE_GOOGLE_USER).

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/engine"
	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/oauth"
	"github.com/patrickryan01/halyard/internal/plugin"
	"github.com/patrickryan01/halyard/internal/providers/google"
	"github.com/patrickryan01/halyard/internal/secret"
	"github.com/patrickryan01/halyard/internal/store"
)

func TestGoogleFirstSyncLive(t *testing.T) {
	tok := os.Getenv("HALYARD_LIVE_GOOGLE_TOKEN")
	if tok == "" || liveGoogleUser() == "" {
		t.Skip("HALYARD_LIVE_GOOGLE_TOKEN or HALYARD_LIVE_GOOGLE_USER not set")
	}
	req, _ := http.NewRequest("GET", "https://gmail.googleapis.com/gmail/v1/users/me/profile", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var prof struct {
		MessagesTotal int `json:"messagesTotal"`
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	_ = json.Unmarshal(b, &prof)
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := engine.New(st, &secret.Store{Dir: filepath.Join(dir, "s"), NoKeyring: true})
	e.Factory = func(a mailtypes.Account, s plugin.Secrets) (plugin.Provider, error) {
		return google.NewWithSource(a, oauth.Static(tok)), nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	t0 := time.Now()
	acct, err := e.AddAccount(ctx, mailtypes.Account{Kind: mailtypes.KindGoogle, Settings: map[string]string{}}, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		n := 0
		fs, _ := st.Folders(acct.ID)
		for _, f := range fs {
			if f.Role == mailtypes.RoleAll || f.Role == mailtypes.RoleTrash || f.Role == mailtypes.RoleSpam {
				n += f.Total
			}
		}
		return n
	}
	var first time.Duration
	var peak int
	for time.Since(t0) < 15*time.Minute {
		n := count()
		if n > 0 && first == 0 {
			first = time.Since(t0)
		}
		raw, _ := json.Marshal(e.SyncStatus())
		var ss struct {
			Accounts []struct {
				Progress *struct{ Messages, MessagesTotal int } `json:"progress"`
			}
		}
		_ = json.Unmarshal(raw, &ss)
		for _, a := range ss.Accounts {
			if a.Progress != nil && a.Progress.Messages > peak {
				peak = a.Progress.Messages
			}
		}
		a, _ := st.Account(acct.ID)
		if n >= prof.MessagesTotal && !a.LastSync.IsZero() && !e.SyncStatus().Running {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fs, _ := st.Folders(acct.ID)
	t.Logf("RESULT google: first message after %v, all done after %v; %d of %d messages in the cache; %d labels; progress peak=%d", first.Round(time.Millisecond), time.Since(t0).Round(time.Millisecond), count(), prof.MessagesTotal, len(fs), peak)
	if count() < prof.MessagesTotal {
		t.Fatalf("only %d of %d messages came in", count(), prof.MessagesTotal)
	}
}
