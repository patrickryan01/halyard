package office

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"testing"

	"github.com/patrickryan01/halyard/internal/office/docexport"
)

// TestServeForProof starts the server on a sample document and waits, so a browser can be pointed at it by hand or by a proof script.
// It does nothing unless HALYARD_OFFICE_SERVE names a folder to work in.
func TestServeForProof(t *testing.T) {
	dir := os.Getenv("HALYARD_OFFICE_SERVE")
	if dir == "" {
		t.Skip("set HALYARD_OFFICE_SERVE to a folder to serve a sample document")
	}
	res := docexport.FromMarkdown([]byte("# Quarterly notes\n\nFirst paragraph with **bold** and *italic* words.\n\n- one\n- two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n"))
	b, err := docexport.DOCX(res.Doc, "Quarterly notes", nil)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "notes.docx")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.Dialogs = devDialogs{dir}
	s.Debug = filepath.Join(dir, "requests.log")
	i, err := s.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := s.URL(i.ID)
	fmt.Println("URL", u)
	os.WriteFile(filepath.Join(dir, "url.txt"), []byte(u), 0o600)
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	<-c
}

// devDialogs answers the open and save windows with fixed places, so a proof script can drive the menus.
type devDialogs struct{ dir string }

func (d devDialogs) Open(title string, f []Filter) (string, error) {
	return filepath.Join(d.dir, "notes.docx"), nil
}
func (d devDialogs) Save(title, name string, f []Filter) (string, error) {
	return filepath.Join(d.dir, "out-"+name), nil
}

// TestWriteSample writes a small .docx where HALYARD_OFFICE_SAMPLE says, for the proof scripts to open in the real window.
func TestWriteSample(t *testing.T) {
	p := os.Getenv("HALYARD_OFFICE_SAMPLE")
	if p == "" {
		t.Skip("set HALYARD_OFFICE_SAMPLE to a file name")
	}
	res := docexport.FromMarkdown([]byte("# Plant floor notes\n\nThis file was opened from the disk with no network.\n\n- line one\n- line two\n"))
	b, err := docexport.DOCX(res.Doc, "Plant floor notes", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
