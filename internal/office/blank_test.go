package office

import (
	"os"
	"path/filepath"
	"testing"
)

// A new file nobody put anything in is dropped when the person leaves it, and nothing is ever written to disk for it.
func TestBlankNewFilesAreDroppedAndNeverWritten(t *testing.T) {
	for _, kind := range []string{KindDoc, KindSheet, KindDeck} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			s, err := Start(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			i, err := s.New(kind, "")
			if err != nil {
				t.Fatal(err)
			}
			if !s.doc(i.ID).Blank() {
				t.Fatal("a file as it was made is blank")
			}
			if !s.DropIfBlank(i.ID) {
				t.Fatal("a blank new file should be dropped")
			}
			if _, ok := s.Info(i.ID); ok {
				t.Fatal("it should no longer be open")
			}
			if s.DropIfBlank(i.ID) {
				t.Fatal("dropping a file that is gone says nothing was dropped")
			}
			if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
				for _, f := range left {
					if filepath.Base(f) != "office-prefs.json" && filepath.Ext(f) != ".json" {
						t.Fatalf("a blank file left %s on disk", f)
					}
				}
			}
		})
	}
}

func TestAFileWithAnythingInItIsKept(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()

	typed, _ := s.New(KindDoc, "")
	if editWith(t, s, typed.ID, 0, "words") != 200 {
		t.Fatal("edit")
	}
	if s.DropIfBlank(typed.ID) {
		t.Fatal("a document with text was dropped")
	}

	named, _ := s.New(KindDoc, "Quarterly plan")
	if s.DropIfBlank(named.ID) {
		t.Fatal("a document with a name of its own was dropped")
	}

	renamed, _ := s.New(KindSheet, "")
	s.doc(renamed.ID).Title = "Budget"
	if s.DropIfBlank(renamed.ID) {
		t.Fatal("a sheet that was renamed was dropped")
	}

	// a file that lives on disk is somebody's file, however empty
	p := filepath.Join(dir, "empty.md")
	if err := os.WriteFile(p, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	onDisk, err := s.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if s.DropIfBlank(onDisk.ID) {
		t.Fatal("a file from disk was dropped")
	}

	// a new file the person saved has a place on disk and is theirs
	saved, _ := s.New(KindDoc, "")
	if _, err := s.SaveAs(saved.ID, filepath.Join(dir, "kept.docx")); err != nil {
		t.Fatal(err)
	}
	if s.DropIfBlank(saved.ID) {
		t.Fatal("a saved file was dropped")
	}
}
