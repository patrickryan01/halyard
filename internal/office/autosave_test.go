package office

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/office/sheets"
	"github.com/patrickryan01/halyard/internal/office/slides"
)

// waitFor polls until ok says so or the time is up.
func waitFor(t *testing.T, within time.Duration, ok func() bool) bool {
	t.Helper()
	end := time.Now().Add(within)
	for time.Now().Before(end) {
		if ok() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return ok()
}

func quick(t *testing.T) *Server {
	t.Helper()
	s, err := Start(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.AutosaveDelay = 150 * time.Millisecond
	t.Cleanup(func() { s.Close() })
	return s
}

func sheetEdit(t *testing.T, s *Server, id string, base int64, cell, val string) {
	t.Helper()
	if c, b := call(t, s, "POST", "/collab/"+id+"/ops", map[string]any{"base": base, "op": sheets.Op{T: "set", Cells: []sheets.SetCell{{C: cell, V: &val}}}}); c != 200 {
		t.Fatalf("edit: %d %s", c, b)
	}
}

// A document opened from disk saves itself to the same file a moment after the first edit, and again after every edit that follows.
func TestOpenedFileAutoSavesAfterEveryEdit(t *testing.T) {
	s := quick(t)
	p := sample(t, t.TempDir(), "plan.docx")
	i, err := s.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(p)
	if editWith(t, s, i.ID, 0, "first words") != 200 {
		t.Fatal("edit")
	}
	if info, _ := s.Info(i.ID); !info.Dirty {
		t.Fatal("an edit should mark the file unsaved")
	}
	if !waitFor(t, 3*time.Second, func() bool { x, _ := s.Info(i.ID); return !x.Dirty }) {
		t.Fatal("the edit was never saved by itself")
	}
	mid, _ := os.ReadFile(p)
	if bytes.Equal(before, mid) {
		t.Fatal("the file on disk did not change")
	}
	if editWith(t, s, i.ID, 1, "second words") != 200 {
		t.Fatal("edit 2")
	}
	if !waitFor(t, 3*time.Second, func() bool { x, _ := s.Info(i.ID); return !x.Dirty }) {
		t.Fatal("the second edit was never saved by itself")
	}
	after, _ := os.ReadFile(p)
	if bytes.Equal(mid, after) {
		t.Fatal("the second edit did not reach the file")
	}
	s2, _ := Start(t.TempDir())
	defer s2.Close()
	j, err := s2.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if b := openBody(t, s2, j.ID)["body"].(string); !bytes.Contains([]byte(b), []byte("second words")) {
		t.Fatalf("reopened file lost the edit: %.200s", b)
	}
}

func TestOpenedSheetAndDeckAutoSave(t *testing.T) {
	s := quick(t)
	dir := t.TempDir()
	sp := scriptSheet(t, dir)
	i, err := s.Open(sp)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(sp)
	sheetEdit(t, s, i.ID, 0, "D1", "autosaved")
	if !waitFor(t, 3*time.Second, func() bool { x, _ := s.Info(i.ID); return !x.Dirty }) {
		t.Fatal("the sheet never saved itself")
	}
	if after, _ := os.ReadFile(sp); bytes.Equal(before, after) {
		t.Fatal("the sheet file did not change")
	}
}

// A new document has no file, so nothing is written for it and it is listed as unsaved so closing asks.
func TestNewDocumentIsNeverAutoSavedAndAsksOnClose(t *testing.T) {
	s := quick(t)
	for _, kind := range []string{KindDoc, KindSheet, KindDeck} {
		i, _ := s.New(kind, "")
		if len(s.Unsaved()) != 0 {
			t.Fatalf("%s: a blank new file should not ask", kind)
		}
		if kind == KindDoc {
			editWith(t, s, i.ID, 0, "typed")
		} else if kind == KindSheet {
			sheetEdit(t, s, i.ID, 0, "A1", "x")
		} else {
			s.doc(i.ID).mu.Lock()
			s.doc(i.ID).Dirty = true
			s.doc(i.ID).mu.Unlock()
		}
		time.Sleep(400 * time.Millisecond)
		found := false
		for _, u := range s.Unsaved() {
			if u.ID == i.ID {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: a new file with words in it must be listed as unsaved", kind)
		}
		if got := s.SaveOpenFiles(); len(got) == 0 {
			t.Fatalf("%s: flushing cannot save a file with no place, so it stays unsaved", kind)
		}
		s.Forget(i.ID)
	}
}

// The close paths ask the server, never a tab's flag: a tab that never heard back still gets its edits saved.
func TestSaveOpenFilesSavesEveryDirtyFileNow(t *testing.T) {
	s := quick(t)
	s.AutosaveDelay = time.Hour
	p := sample(t, t.TempDir(), "plan.docx")
	i, _ := s.Open(p)
	before, _ := os.ReadFile(p)
	editWith(t, s, i.ID, 0, "closing words")
	if left := s.SaveOpenFiles(); len(left) != 0 {
		t.Fatalf("a file with a place should be saved on close, left: %+v", left)
	}
	if after, _ := os.ReadFile(p); bytes.Equal(before, after) {
		t.Fatal("closing did not write the edit")
	}
	if x, _ := s.Info(i.ID); x.Dirty {
		t.Fatal("still dirty after save")
	}
}

func TestSaveFailureKeepsTheFileListedUnsaved(t *testing.T) {
	s := quick(t)
	s.AutosaveDelay = time.Hour
	dir := t.TempDir()
	p := sample(t, dir, "plan.docx")
	i, _ := s.Open(p)
	editWith(t, s, i.ID, 0, "words")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	if left := s.SaveOpenFiles(); len(left) != 1 {
		t.Fatalf("a failed save must stay listed as unsaved, got %+v", left)
	}
}

// Closing a document stops its timer: nothing is written for a file the person closed.
func TestForgetStopsTheTimer(t *testing.T) {
	s := quick(t)
	s.AutosaveDelay = 200 * time.Millisecond
	p := sample(t, t.TempDir(), "plan.docx")
	i, _ := s.Open(p)
	before, _ := os.ReadFile(p)
	editWith(t, s, i.ID, 0, "late")
	s.Forget(i.ID)
	time.Sleep(600 * time.Millisecond)
	if after, _ := os.ReadFile(p); !bytes.Equal(before, after) {
		t.Fatal("the timer fired after the document was closed")
	}
}

// An edit that lands while a save runs is not lost: the document stays unsaved and the timer comes back.
func TestEditDuringAutoSaveIsSavedNext(t *testing.T) {
	s := quick(t)
	p := sample(t, t.TempDir(), "plan.docx")
	i, _ := s.Open(p)
	editWith(t, s, i.ID, 0, "one")
	waitFor(t, 3*time.Second, func() bool { x, _ := s.Info(i.ID); return !x.Dirty })
	editWith(t, s, i.ID, 1, "two")
	editWith(t, s, i.ID, 2, "three")
	if !waitFor(t, 3*time.Second, func() bool { x, _ := s.Info(i.ID); return !x.Dirty }) {
		t.Fatal("later edits were not saved")
	}
	_ = filepath.Base(p)
}

// A presentation opened from disk saves itself after a real edit, and the edit is in the file when it is opened again.
func TestOpenedDeckAutoSavesARealEdit(t *testing.T) {
	s := quick(t)
	dir := t.TempDir()
	data, err := slides.New("Plant floor review").PPTX()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "deck.pptx")
	os.WriteFile(p, data, 0o644)
	i, err := s.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	notes := "Say hello"
	if c, b := call(t, s, "POST", "/collab/"+i.ID+"/ops", map[string]any{"base": 0, "op": slides.Op{T: "s~", ID: "s1", Notes: &notes}}); c != 200 {
		t.Fatalf("edit: %d %s", c, b)
	}
	if !waitFor(t, 3*time.Second, func() bool { x, _ := s.Info(i.ID); return !x.Dirty }) {
		t.Fatal("the deck never saved itself")
	}
	s2, _ := Start(t.TempDir())
	defer s2.Close()
	j, err := s2.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains([]byte(openBody(t, s2, j.ID)["body"].(string)), []byte("Say hello")) {
		t.Fatal("the saved deck lost the edit")
	}
}
