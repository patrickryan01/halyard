package engine

import (
	"path/filepath"
	"testing"

	"github.com/patrickryan01/halyard/internal/secret"
	"github.com/patrickryan01/halyard/internal/store"
)

func TestSettingsCatalog(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	e := New(st, &secret.Store{Dir: t.TempDir(), NoKeyring: true})
	got := e.Settings()
	for _, k := range []string{"notifySound", "composeFormat", "theme", "undoSeconds", "chatHidden", "defaultProtect"} {
		if _, ok := got[k]; !ok {
			t.Fatalf("setting %s is not in the catalog", k)
		}
	}
	if got["composeFormat"] != "html" || got["notifySound"] != "false" {
		t.Fatalf("defaults: %v", got)
	}
	if err := st.SetSetting("composeFormat", "plain"); err != nil {
		t.Fatal(err)
	}
	if e.Settings()["composeFormat"] != "plain" {
		t.Fatal("a changed setting is read back")
	}
	if len(SettingKeys()) != len(SettingDefaults) {
		t.Fatal("keys and defaults disagree")
	}
}
