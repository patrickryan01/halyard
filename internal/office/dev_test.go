package office

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"testing"

	"github.com/patrickryan01/halyard/internal/office/docexport"
	"github.com/patrickryan01/halyard/internal/office/sheets"
	"github.com/patrickryan01/halyard/internal/office/slides"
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
	if len(f) > 0 {
		switch f[0].Name {
		case "Sheets":
			return filepath.Join(d.dir, "plan.xlsx"), nil
		case "Presentations":
			return filepath.Join(d.dir, "deck.pptx"), nil
		}
	}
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

// TestServeKindsForProof is TestServeForProof with one file of each kind: it writes notes.docx, plan.xlsx and deck.pptx into the folder,
// opens all three and prints a URL line for each, then waits. It does nothing unless HALYARD_OFFICE_SERVE names a folder.
func TestServeKindsForProof(t *testing.T) {
	dir := os.Getenv("HALYARD_OFFICE_SERVE")
	if dir == "" || os.Getenv("HALYARD_OFFICE_KINDS") == "" {
		t.Skip("set HALYARD_OFFICE_SERVE and HALYARD_OFFICE_KINDS")
	}
	res := docexport.FromMarkdown([]byte("# Quarterly notes\n\nFirst paragraph.\n"))
	b, err := docexport.DOCX(res.Doc, "Quarterly notes", nil)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "notes.docx"), b, 0o644)
	g, err := sheets.FromCSV([]byte("Item,Qty,Price\nBolts,10,2.5\nNuts,20,1.25\nWashers,30,0.5\nTotal,=SUM(B2:B4),\"=SUMPRODUCT(B2:B4,C2:C4)\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	xb, err := g.XLSX()
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "plan.xlsx"), xb, 0o644)
	pb, err := slides.New("Plant floor review").PPTX()
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "deck.pptx"), pb, 0o644)
	s, err := Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.Dialogs = devDialogs{dir}
	s.Debug = filepath.Join(dir, "requests.log")
	for _, n := range []string{"notes.docx", "plan.xlsx", "deck.pptx"} {
		i, err := s.Open(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		u, _ := s.URL(i.ID)
		fmt.Println("URL", i.Kind, i.ID, u)
	}
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	<-c
}

// TestWriteKindSamples writes plan.xlsx and deck.pptx into the folder HALYARD_OFFICE_SAMPLEDIR names, for the proof scripts to open in the real window.
func TestWriteKindSamples(t *testing.T) {
	dir := os.Getenv("HALYARD_OFFICE_SAMPLEDIR")
	if dir == "" {
		t.Skip("set HALYARD_OFFICE_SAMPLEDIR to a folder")
	}
	g, err := sheets.FromCSV([]byte("Item,Qty,Price\nBolts,10,2.5\nNuts,20,1.25\nWashers,30,0.5\nTotal,=SUM(B2:B4),\"=SUMPRODUCT(B2:B4,C2:C4)\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	xb, err := g.XLSX()
	if err != nil {
		t.Fatal(err)
	}
	pb, err := slides.New("Plant floor review").PPTX()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plan.xlsx"), xb, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "deck.pptx"), pb, 0o644); err != nil {
		t.Fatal(err)
	}
}
