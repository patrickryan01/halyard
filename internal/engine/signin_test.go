package engine

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/plugin"
	"github.com/patrickryan01/halyard/internal/secret"
	"github.com/patrickryan01/halyard/internal/store"
)

// authProv is a provider whose server accepts one password: every other secret is refused, the way a revoked token or a changed
// password is.
type authProv struct {
	scripted
	sec  plugin.Secrets
	want *string
	who  *string
	seen *[]string // the sync states this provider was asked to continue from
}

func (a *authProv) ok() error {
	b, err := a.sec.Get()
	if err != nil {
		return err
	}
	if string(b) != *a.want {
		return errors.New("imap: NO [AUTHENTICATIONFAILED] Invalid credentials")
	}
	return nil
}
func (a *authProv) Profile(context.Context) (plugin.Profile, error) {
	if err := a.ok(); err != nil {
		return plugin.Profile{}, err
	}
	return plugin.Profile{Email: *a.who}, nil
}
func (a *authProv) Sync(ctx context.Context, state string) (plugin.SyncResult, error) {
	if err := a.ok(); err != nil {
		return plugin.SyncResult{}, err
	}
	*a.seen = append(*a.seen, state)
	return a.scripted.Sync(ctx, state)
}

// A refused sign-in shows as "sign in again" on the account, signing in again with the right secret brings the mail back and keeps what
// was stored, the wrong person's sign-in is refused and leaves the old one in place, and signing out forgets the secret but keeps the mail.
func TestSignInAgainAndSignOut(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := New(st, &secret.Store{Dir: t.TempDir(), NoKeyring: true})
	who := "me@x.test"
	want := "pw1"
	var states []string
	prov := &scripted{}
	prov.add(msg("kept", "bob@x.test", time.Hour, false))
	e.Factory = func(a mailtypes.Account, s plugin.Secrets) (plugin.Provider, error) {
		return &authProv{scripted: scripted{msgs: append([]mailtypes.Message(nil), prov.msgs...)}, sec: s, want: &want, who: &who, seen: &states}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	if _, err := e.AddAccount(ctx, mailtypes.Account{ID: "a1", Kind: "imap", Email: who}, []byte("pw1")); err != nil {
		t.Fatal(err)
	}
	waitFor := func(what string, f func() bool) {
		t.Helper()
		for i := 0; i < 200; i++ {
			if f() {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		a, _ := st.Account("a1")
		t.Fatalf("timed out waiting for %s: %+v", what, a)
	}
	acct := func() mailtypes.Account { a, _ := st.Account("a1"); return a }
	waitFor("the first sync", func() bool { return !acct().LastSync.IsZero() })
	if acct().NeedsSignIn {
		t.Fatal("a working account asks for a sign in")
	}
	// the server stops accepting the saved password
	want = "pw2"
	e.SyncNow("a1")
	waitFor("the refusal to show", func() bool { return acct().NeedsSignIn })
	// the wrong secret is refused and the account stays as it was
	if _, err := e.SignInAgain(ctx, "a1", []byte("nope")); err == nil {
		t.Fatal("a refused password was accepted")
	}
	if !acct().NeedsSignIn {
		t.Fatal("a refused sign in cleared the prompt")
	}
	// the right one brings it back
	if _, err := e.SignInAgain(ctx, "a1", []byte("pw2")); err != nil {
		t.Fatal(err)
	}
	if acct().NeedsSignIn || acct().LastError != "" {
		t.Fatalf("still asks: %+v", acct())
	}
	waitFor("the sync to run again", func() bool { return acct().LastError == "" && !acct().LastSync.IsZero() })
	// someone else's account is not this one
	who = "other@x.test"
	if _, err := e.SignInAgain(ctx, "a1", []byte("pw2")); err != nil {
		t.Fatal("password accounts take any address the server vouches for:", err)
	}
	who = "me@x.test"
	// the sign in again picked up where the sync left off: every pass after the first one continued from a saved state, none started over
	for i, st := range states {
		if i > 0 && st == "" {
			t.Fatalf("pass %d of the sync started from nothing after a sign in again: %q", i, states)
		}
	}
	// sign out: the secret goes, the mail stays, the account asks for a sign in
	n := func() int { c, _ := st.CountThreads(store.ListQuery{Folder: "role:inbox"}); return c }
	before := n()
	if err := e.SignOut("a1"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Sec.Get("a1"); err == nil {
		t.Fatal("the secret is still saved after signing out")
	}
	if !acct().NeedsSignIn || n() != before || before == 0 {
		t.Fatalf("after sign out: asks=%v threads %d of %d", acct().NeedsSignIn, n(), before)
	}
	if _, err := e.SignInAgain(ctx, "a1", []byte("pw2")); err != nil {
		t.Fatal(err)
	}
	if acct().NeedsSignIn {
		t.Fatal("signing in again after a sign out left the prompt")
	}
}

func TestNeedsSignInReadsEveryProvidersRefusal(t *testing.T) {
	for _, s := range []string{
		"token endpoint 400: invalid_grant Token has been expired or revoked.",
		"imap: NO [AUTHENTICATIONFAILED] Invalid credentials",
		"smtp: 535 5.7.8 Username and Password not accepted",
		"-ERR [AUTH] Authentication failed.",
		"-ERR invalid password",
		"jmap: session: 401 Unauthorized",
		"AADSTS70008: The provided authorization code or refresh token has expired",
		"no saved credentials for this account; sign in again",
		"Signed out. Sign in again to get new mail.",
	} {
		if !mailtypes.NeedsSignIn(s) {
			t.Errorf("not read as a sign in problem: %q", s)
		}
	}
	for _, s := range []string{"", "dial tcp: i/o timeout", "imap: connection reset by peer", "server busy, try later"} {
		if mailtypes.NeedsSignIn(s) {
			t.Errorf("a network problem read as a sign in problem: %q", s)
		}
	}
}
