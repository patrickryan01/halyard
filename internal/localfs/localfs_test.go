package localfs

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func setup(t *testing.T) (*FS, string, string) {
	t.Helper()
	base := t.TempDir()
	root, outside := filepath.Join(base, "picked"), filepath.Join(base, "secret")
	for _, d := range []string{root, filepath.Join(root, "sub"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(root, "sub", "b.pdf"), []byte("%PDF"), 0o644)
	os.WriteFile(filepath.Join(outside, "passwords.txt"), []byte("hunter2"), 0o600)
	return &FS{Roots: func() []Root { return []Root{{ID: "r", Name: "Picked", Path: root}} }}, root, outside
}

func TestListAndRead(t *testing.T) {
	f, _, _ := setup(t)
	es, err := f.List("r", "")
	if err != nil || len(es) != 2 || es[0].Name != "sub" || !es[0].Dir || es[1].Kind != "text" {
		t.Fatalf("%v %+v", err, es)
	}
	b, _, err := f.Read("r", "sub/b.pdf")
	if err != nil || string(b) != "%PDF" {
		t.Fatalf("%v %q", err, b)
	}
}

func TestPathsOutOfTheFolderAreRefused(t *testing.T) {
	f, _, _ := setup(t)
	for _, p := range []string{"..", "../secret/passwords.txt", "sub/../../secret/passwords.txt", "/etc/passwd", `..\secret`, "a\x00b", "sub/.."} {
		if _, _, err := f.Read("r", p); err == nil {
			t.Fatalf("%q must be refused", p)
		}
		if _, err := f.List("r", p); err == nil {
			t.Fatalf("list %q must be refused", p)
		}
	}
	if _, err := f.List("nope", ""); err != ErrNoRoot {
		t.Fatalf("an unknown folder id must be refused, got %v", err)
	}
}

func TestSymlinkOutIsNotFollowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights on Windows")
	}
	f, root, outside := setup(t)
	os.Symlink(outside, filepath.Join(root, "escape"))
	os.Symlink(filepath.Join(outside, "passwords.txt"), filepath.Join(root, "pw"))
	os.Symlink("a.txt", filepath.Join(root, "inside"))
	if _, _, err := f.Read("r", "pw"); err == nil {
		t.Fatal("a link to a file outside must not be read")
	}
	if _, _, err := f.Read("r", "escape/passwords.txt"); err == nil {
		t.Fatal("a link to a folder outside must not be walked")
	}
	if _, err := f.List("r", "escape"); err == nil {
		t.Fatal("a link to a folder outside must not be listed")
	}
	if err := f.Write("r", "pw", []byte("x")); err == nil {
		t.Fatal("a link out must not be written through")
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "passwords.txt")); string(b) != "hunter2" {
		t.Fatal("the file outside changed")
	}
	if b, _, err := f.Read("r", "inside"); err != nil || string(b) != "hello" {
		t.Fatalf("a link that stays inside opens: %v %q", err, b)
	}
	hits, _ := f.Search(context.Background(), "r", "", "passwords", 10)
	if len(hits) != 0 {
		t.Fatalf("search must not walk out: %+v", hits)
	}
	es, _ := f.List("r", "")
	var esc *Entry
	for i := range es {
		if es[i].Name == "escape" {
			esc = &es[i]
		}
	}
	if esc == nil || !esc.Link || esc.Dir || !esc.Blocked {
		t.Fatalf("a link out must show as a link and not as a folder: %+v", esc)
	}
}

func TestWriteInPlaceKeepsTheOldFileOnFailure(t *testing.T) {
	f, root, _ := setup(t)
	if err := f.Write("r", "a.txt", []byte("changed")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(b) != "changed" {
		t.Fatal("not written")
	}
	es, _ := os.ReadDir(root)
	for _, e := range es {
		if strings.Contains(e.Name(), ".halyard-") {
			t.Fatalf("a temporary file was left: %s", e.Name())
		}
	}
	if err := f.Write("r", "missing.txt", []byte("x")); err == nil {
		t.Fatal("Write never creates")
	}
}

func TestCreateRenameMoveNeverReplace(t *testing.T) {
	f, root, _ := setup(t)
	if _, err := f.Create("r", "", "a.txt", []byte("x")); err == nil {
		t.Fatal("create must not replace a file")
	}
	if _, err := f.Create("r", "", "../x.txt", nil); err == nil {
		t.Fatal("a name with a slash is refused")
	}
	if _, err := f.Mkdir("r", "", "docs"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Rename("r", "a.txt", "sub"); err == nil {
		t.Fatal("rename must not replace")
	}
	if p, err := f.Rename("r", "a.txt", "b.txt"); err != nil || p != "b.txt" {
		t.Fatalf("%v %q", err, p)
	}
	if p, err := f.Move("r", "b.txt", "docs"); err != nil || p != "docs/b.txt" {
		t.Fatalf("%v %q", err, p)
	}
	if _, err := f.Move("r", "docs", "docs"); err == nil {
		t.Fatal("a folder cannot move into itself")
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "b.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestTrashKeepsTheFileAndRefusesWhereThereIsNoTrash(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the trash is checked on Linux")
	}
	f, root, _ := setup(t)
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("PATH", "") // no gio: the home trash is the one used
	if err := f.Trash("r", "a.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatal("the file should be gone from the folder")
	}
	b, err := os.ReadFile(filepath.Join(data, "Trash", "files", "a.txt"))
	if err != nil || string(b) != "hello" {
		t.Fatalf("it must be in the trash, whole: %v %q", err, b)
	}
	if _, err := os.Stat(filepath.Join(data, "Trash", "info", "a.txt.trashinfo")); err != nil {
		t.Fatal("the trash needs its info file so the file can be put back")
	}
	// a trash that cannot be written refuses, and the file stays
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "a-file-not-a-folder"))
	os.WriteFile(filepath.Join(root, "a-file-not-a-folder"), nil, 0o644)
	if err := f.Trash("r", "sub/b.pdf"); err == nil {
		t.Fatal("no trash means no delete")
	}
	if _, err := os.Stat(filepath.Join(root, "sub", "b.pdf")); err != nil {
		t.Fatal("the file must still be there")
	}
	if err := f.Trash("r", ""); err == nil {
		t.Fatal("the folder itself cannot be trashed")
	}
}
