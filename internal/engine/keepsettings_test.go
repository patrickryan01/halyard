package engine

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/mailtypes"
	"github.com/patrickryan01/halyard/internal/plugin"
	"github.com/patrickryan01/halyard/internal/secret"
	"github.com/patrickryan01/halyard/internal/store"
)

func keepEngine(t *testing.T, dir string) (*Engine, *store.Store, *secret.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	sec := &secret.Store{Dir: filepath.Join(dir, "secrets"), NoKeyring: true}
	e := New(st, sec)
	who, want := "jeff@x.test", "pw1"
	var states []string
	e.Factory = func(a mailtypes.Account, s plugin.Secrets) (plugin.Provider, error) {
		return &authProv{scripted: scripted{}, sec: s, want: &want, who: &who, seen: &states}, nil
	}
	return e, st, sec
}

// what a person sets on an account and its identities, the way the settings screen saves it
func setUp(t *testing.T, st *store.Store, id string) {
	t.Helper()
	a, err := st.Account(id)
	if err != nil {
		t.Fatal(err)
	}
	a.Name, a.Signature, a.Color = "Jeff Ryan, Fireball Industries", "Jeff Ryan\nSales, Fireball Industries\n216-555-0100", "#12a594"
	a.Settings["labelled"] = "yes"
	if err := st.PutAccount(a); err != nil {
		t.Fatal(err)
	}
	ids, _ := st.Identities(id)
	for _, i := range ids {
		i.Name, i.ReplyTo, i.Signature, i.Default = "Jeff Ryan", "sales@x.test", "Jeff Ryan\nSales", true
		if _, err := st.PutIdentity(i); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.PutIdentity(mailtypes.Identity{AccountID: id, Name: "Fireball Sales", Email: "sales@x.test", Signature: "The sales desk"}); err != nil {
		t.Fatal(err)
	}
}

func mustKeep(t *testing.T, st *store.Store, id string) {
	t.Helper()
	a, err := st.Account(id)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "Jeff Ryan, Fireball Industries" || a.Signature != "Jeff Ryan\nSales, Fireball Industries\n216-555-0100" || a.Color != "#12a594" || a.Settings["labelled"] != "yes" {
		t.Fatalf("an account setting was lost: %+v", a)
	}
	ids, _ := st.Identities(id)
	if len(ids) != 2 {
		t.Fatalf("identities: %+v", ids)
	}
	for _, i := range ids {
		switch i.Email {
		case "jeff@x.test":
			if i.Name != "Jeff Ryan" || i.ReplyTo != "sales@x.test" || i.Signature != "Jeff Ryan\nSales" || !i.Default {
				t.Fatalf("the identity lost a setting: %+v", i)
			}
		case "sales@x.test":
			if i.Name != "Fireball Sales" || i.Signature != "The sales desk" {
				t.Fatalf("the added identity lost a setting: %+v", i)
			}
		default:
			t.Fatalf("unexpected identity %+v", i)
		}
	}
}

// Signing in again, adding the same address a second time, a restart and an identity refresh from the server all keep the name, signature,
// color, settings and identities a person set.
func TestEverySettingSurvivesSigningInAgain(t *testing.T) {
	dir := t.TempDir()
	e, st, _ := keepEngine(t, dir)
	defer st.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	a, err := e.AddAccount(ctx, mailtypes.Account{Kind: "imap", Email: "jeff@x.test", Settings: map[string]string{"imap_host": "imap.x.test"}}, []byte("pw1"))
	if err != nil {
		t.Fatal(err)
	}
	setUp(t, st, a.ID)
	mustKeep(t, st, a.ID)

	// the same address added again, as a person does when the window asks them to sign in
	b, err := e.AddAccount(ctx, mailtypes.Account{Kind: "imap", Email: "JEFF@x.test", Settings: map[string]string{"imap_host": "imap2.x.test"}}, []byte("pw1"))
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != a.ID {
		t.Fatalf("adding the same address made a second account %s next to %s", b.ID, a.ID)
	}
	if all, _ := st.Accounts(); len(all) != 1 {
		t.Fatalf("%d accounts after adding the same address again", len(all))
	}
	mustKeep(t, st, a.ID)
	if got, _ := st.Account(a.ID); got.Settings["imap_host"] != "imap2.x.test" {
		t.Fatalf("the new server address was not taken: %+v", got.Settings)
	}

	// sign in again on the account itself
	if _, err := e.SignInAgain(ctx, a.ID, []byte("pw1")); err != nil {
		t.Fatal(err)
	}
	mustKeep(t, st, a.ID)

	// the server's own list of addresses fills in what the person left empty and changes nothing they set
	if err := st.ReplaceProviderIdentities(a.ID, []mailtypes.Identity{{Name: "Server Name", Email: "jeff@x.test", Default: false}, {Name: "Server Sales", Email: "sales@x.test", ReplyTo: "elsewhere@x.test"}}); err != nil {
		t.Fatal(err)
	}
	mustKeep(t, st, a.ID)
}

// A person who was signed out and added the address again before this fix has two records of it. The one that works takes what the person
// set on the old one, once, and an edit made after that is kept.
func TestADuplicateRecordGivesBackTheOldSettings(t *testing.T) {
	dir := t.TempDir()
	e, st, sec := keepEngine(t, dir)
	defer st.Close()
	// the old record, as 1.0.14 left it: a name, a signature, an identity, and no working sign-in
	if err := st.PutAccount(mailtypes.Account{ID: "old", Kind: "imap", Email: "jeff@x.test", Settings: map[string]string{"imap_host": "imap.x.test"}}); err != nil {
		t.Fatal(err)
	}
	setUp(t, st, "old")
	_ = st.SetAccountError("old", "imap: NO [AUTHENTICATIONFAILED] Invalid credentials")
	// the new record, added fresh after the sign-in went: the server's name and no signature
	if err := st.PutAccount(mailtypes.Account{ID: "new", Kind: "imap", Email: "jeff@x.test", Name: "jeff", Settings: map[string]string{"imap_host": "imap.x.test"}}); err != nil {
		t.Fatal(err)
	}
	if err := sec.Put("new", []byte("pw1")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	got, _ := st.Account("new")
	if got.Name != "Jeff Ryan, Fireball Industries" || got.Signature == "" || got.Color != "#12a594" {
		t.Fatalf("the working account did not get the old settings: %+v", got)
	}
	ids, _ := st.Identities("new")
	found := false
	for _, i := range ids {
		if i.Email == "sales@x.test" && i.Signature == "The sales desk" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the added identity did not come over: %+v", ids)
	}
	// the person edits the name afterwards; the next start leaves it alone
	got.Name = "Jeff R."
	if err := st.PutAccount(got); err != nil {
		t.Fatal(err)
	}
	e.Stop()
	e2 := New(st, sec)
	e2.Factory = e.Factory
	if err := e2.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e2.Stop()
	time.Sleep(50 * time.Millisecond)
	if again, _ := st.Account("new"); again.Name != "Jeff R." {
		t.Fatalf("a later edit was undone: %q", again.Name)
	}
	// nothing was removed
	if all, _ := st.Accounts(); len(all) != 2 {
		t.Fatalf("accounts: %d", len(all))
	}
}

// Two accounts that both work are two accounts: nothing is merged.
func TestTwoWorkingAccountsOfOneAddressAreLeftAlone(t *testing.T) {
	dir := t.TempDir()
	e, st, sec := keepEngine(t, dir)
	defer st.Close()
	for _, id := range []string{"a", "b"} {
		if err := st.PutAccount(mailtypes.Account{ID: id, Kind: "imap", Email: "jeff@x.test", Name: id, Settings: map[string]string{}}); err != nil {
			t.Fatal(err)
		}
		_ = sec.Put(id, []byte("pw1"))
	}
	setUp(t, st, "a")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	if b, _ := st.Account("b"); b.Name != "b" || b.Signature != "" {
		t.Fatalf("a working account was changed: %+v", b)
	}
}
