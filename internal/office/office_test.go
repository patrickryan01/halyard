package office

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/patrickryan01/halyard/internal/office/docexport"
	"github.com/patrickryan01/halyard/internal/office/sheets"
	"github.com/patrickryan01/halyard/internal/office/slides"
)

func call(t *testing.T, s *Server, method, path string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "http://"+s.Addr+path, rd)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func sample(t *testing.T, dir, name string) string {
	t.Helper()
	res := docexport.FromMarkdown([]byte("# Plan\n\nFirst **bold** line.\n\n- one\n- two\n"))
	var b []byte
	var err error
	switch Ext(name) {
	case "docx":
		b, err = docexport.DOCX(res.Doc, "Plan", nil)
	case "odt":
		b, err = docexport.ODT(res.Doc, "Plan", nil)
	case "rtf":
		b = docexport.RTF(res.Doc, nil)
	case "md":
		b = []byte(docexport.Markdown(res.Doc))
	case "txt":
		b = []byte(docexport.Text(res.Doc))
	}
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// editWith sends one edit the way the editor does: steps against the revision held, and the document they leave.
func editWith(t *testing.T, s *Server, id string, base int64, text string) int {
	t.Helper()
	doc := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`
	code, _ := call(t, s, "POST", "/collab/"+id+"/ops", map[string]any{"base": base, "op": map[string]any{"steps": []any{map[string]any{"stepType": "replace"}}, "doc": json.RawMessage(doc), "client": "t"}})
	return code
}

// A file of each kind opens, an edit is kept, a save writes it back, and opening the saved file again shows the edit. No network is used:
// the server is the loopback listener and the files are in a temp folder.
func TestOpenEditSaveReopen(t *testing.T) {
	for _, ext := range []string{"docx", "odt", "rtf", "md", "txt"} {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			s, err := Start(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			p := sample(t, dir, "plan."+ext)
			i, err := s.Open(p)
			if err != nil {
				t.Fatal(err)
			}
			code, b := call(t, s, "GET", "/collab/"+i.ID+"/open", nil)
			var st struct {
				Kind, Format, Body string
				Rev                int64
			}
			_ = json.Unmarshal(b, &st)
			if code != 200 || st.Format != "rich" || !strings.Contains(st.Body, "Plan") {
				t.Fatalf("open: %d %s", code, b)
			}
			if c := editWith(t, s, i.ID, 0, "Edited offline ZEBRA"); c != 200 {
				t.Fatalf("submit %d", c)
			}
			if c := editWith(t, s, i.ID, 0, "stale"); c != http.StatusConflict {
				t.Fatalf("a stale edit must be answered behind, got %d", c)
			}
			if in, _ := s.Info(i.ID); !in.Dirty {
				t.Fatal("an edited file should be marked changed")
			}
			if _, err := s.Save(i.ID); err != nil {
				t.Fatal(err)
			}
			if in, _ := s.Info(i.ID); in.Dirty {
				t.Fatal("a saved file should not be marked changed")
			}
			s2, _ := Start("")
			defer s2.Close()
			j, err := s2.Open(p)
			if err != nil {
				t.Fatal(err)
			}
			_, b = call(t, s2, "GET", "/collab/"+j.ID+"/open", nil)
			if !strings.Contains(string(b), "ZEBRA") {
				t.Fatalf("the saved %s lost the edit: %s", ext, b)
			}
		})
	}
}

func TestExportsAndSaveAs(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, err := s.Open(sample(t, dir, "plan.docx"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"pdf", "odt", "rtf", "md", "txt", "html", "docx", "epub"} {
		out := filepath.Join(dir, "x."+f)
		if _, err := s.ExportTo(i.ID, out); err != nil {
			t.Fatalf("export %s: %v", f, err)
		}
		if st, err := os.Stat(out); err != nil || st.Size() == 0 {
			t.Fatalf("export %s wrote nothing", f)
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "x.pdf"))
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
	// export leaves the document's own file where it was
	if in, _ := s.Info(i.ID); filepath.Base(in.Path) != "plan.docx" {
		t.Fatalf("export moved the file to %s", in.Path)
	}
	if _, err := s.SaveAs(i.ID, filepath.Join(dir, "copy.odt")); err != nil {
		t.Fatal(err)
	}
	if in, _ := s.Info(i.ID); filepath.Base(in.Path) != "copy.odt" {
		t.Fatal("save as must make the new file the document's file")
	}
	if _, err := s.SaveAs(i.ID, filepath.Join(dir, "no.pdf")); err == nil {
		t.Fatal("a PDF is an export, not a place to keep an editable document")
	}
}

func TestNewDocumentNeedsAPlaceThenSaves(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, _ := s.New(KindDoc, "")
	if _, err := s.Save(i.ID); !IsNoPath(err) {
		t.Fatalf("a new document has no file yet: %v", err)
	}
	if editWith(t, s, i.ID, 0, "Hello new") != 200 {
		t.Fatal("edit")
	}
	if _, err := s.SaveAs(i.ID, filepath.Join(dir, "new.docx")); err != nil {
		t.Fatal(err)
	}
	j, err := s.Open(filepath.Join(dir, "new.docx"))
	if err != nil || j.ID != i.ID {
		t.Fatalf("a file that is already open is not read again: %v %v", j, err)
	}
}

func TestRequestsNeedTheSecretOrSameOrigin(t *testing.T) {
	s, _ := Start("")
	defer s.Close()
	i, _ := s.New(KindDoc, "x")
	resp, _ := http.Get("http://" + s.Addr + "/collab/" + i.ID + "/open")
	if resp.StatusCode != 401 {
		t.Fatalf("a request with no proof it came from the page must be refused, got %d", resp.StatusCode)
	}
	u, _ := s.URL(i.ID)
	resp, _ = http.Get(u)
	if resp.StatusCode != 200 {
		t.Fatalf("the frame address must open once: %d", resp.StatusCode)
	}
	resp, _ = http.Get(u)
	if resp.StatusCode != 401 {
		t.Fatalf("the secret must work once, got %d", resp.StatusCode)
	}
}

func TestDictionaryAndBlocksSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	call(t, s, "POST", "/dictionary", map[string]any{"word": "Halyard"})
	call(t, s, "POST", "/doc-blocks", map[string]any{"name": "sig", "content": []any{map[string]any{"type": "paragraph"}}})
	s.Close()
	s2, _ := Start(dir)
	defer s2.Close()
	_, b := call(t, s2, "GET", "/dictionary.json", nil)
	if !strings.Contains(string(b), "Halyard") {
		t.Fatalf("dictionary lost: %s", b)
	}
	_, b = call(t, s2, "GET", "/doc-blocks.json", nil)
	if !strings.Contains(string(b), "sig") {
		t.Fatalf("blocks lost: %s", b)
	}
}

// The editor tidies a document as it opens and sends that as an edit. Tidying is not a change the person made, so the file is not marked changed until the
// words differ from what was read, and it is not marked changed again once they match what was saved.
func TestTidyingIsNotAChange(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, _ := s.Open(sample(t, dir, "plan.docx"))
	_, b := call(t, s, "GET", "/collab/"+i.ID+"/open", nil)
	var st struct{ Body string }
	_ = json.Unmarshal(b, &st)
	same := func(base int64, doc string) {
		call(t, s, "POST", "/collab/"+i.ID+"/ops", map[string]any{"base": base, "op": map[string]any{"steps": []any{map[string]any{"stepType": "replace"}}, "doc": json.RawMessage(doc), "client": "t"}})
	}
	same(0, st.Body)
	if in, _ := s.Info(i.ID); in.Dirty {
		t.Fatal("the same words are not a change")
	}
	same(1, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"changed"}]}]}`)
	if in, _ := s.Info(i.ID); !in.Dirty {
		t.Fatal("different words are a change")
	}
	if _, err := s.Save(i.ID); err != nil {
		t.Fatal(err)
	}
	if in, _ := s.Info(i.ID); in.Dirty {
		t.Fatal("saved is not changed")
	}
}

// ---- Sheets and Slides ----

func openBody(t *testing.T, s *Server, id string) map[string]any {
	t.Helper()
	code, b := call(t, s, "GET", "/collab/"+id+"/open", nil)
	if code != 200 {
		t.Fatalf("open %d %s", code, b)
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func TestKindOf(t *testing.T) {
	for ext, want := range map[string]string{"docx": KindDoc, "md": KindDoc, "xlsx": KindSheet, "ODS": KindSheet, "csv": KindSheet, "pptx": KindDeck, "odp": KindDeck, "exe": "", "": ""} {
		if got := KindOf(ext); got != want {
			t.Errorf("KindOf(%q) = %q, want %q", ext, got, want)
		}
	}
}

// A sheet of each kind of file opens, a formula is worked out, an edit is kept, a save writes it back, and the saved file opens again with the edit.
func TestSheetOpenEditSaveReopen(t *testing.T) {
	for _, ext := range []string{"xlsx", "ods", "csv"} {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			g, err := sheets.FromCSV([]byte("Item,Qty\nBolts,10\nNuts,20\n"))
			if err != nil {
				t.Fatal(err)
			}
			var data []byte
			switch ext {
			case "xlsx":
				data, err = g.XLSX()
			case "ods":
				data, err = g.ODS()
			default:
				data, err = g.CSV()
			}
			if err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(dir, "plan."+ext)
			if err := os.WriteFile(p, data, 0o644); err != nil {
				t.Fatal(err)
			}
			s, err := Start(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			i, err := s.Open(p)
			if err != nil || i.Kind != KindSheet {
				t.Fatalf("open: %v %+v", err, i)
			}
			st := openBody(t, s, i.ID)
			if st["kind"] != "sheet" || !strings.Contains(st["body"].(string), "Bolts") {
				t.Fatalf("state %v", st)
			}
			v := "Washers"
			op := sheets.Op{T: "set", Cells: []sheets.SetCell{{C: "A4", V: &v}}}
			code, b := call(t, s, "POST", "/collab/"+i.ID+"/ops", map[string]any{"base": 0, "op": op})
			if code != 200 {
				t.Fatalf("submit %d %s", code, b)
			}
			if info, _ := s.Info(i.ID); !info.Dirty {
				t.Fatal("an edit should mark the file unsaved")
			}
			if _, err := s.Save(i.ID); err != nil {
				t.Fatal(err)
			}
			if info, _ := s.Info(i.ID); info.Dirty {
				t.Fatal("a save should clear the unsaved mark")
			}
			s2, _ := Start(dir)
			defer s2.Close()
			j, err := s2.Open(p)
			if err != nil {
				t.Fatal(err)
			}
			if body := openBody(t, s2, j.ID)["body"].(string); !strings.Contains(body, "Washers") || !strings.Contains(body, "Nuts") {
				t.Fatalf("saved file lost something: %s", body)
			}
		})
	}
}

// An edit written against an older revision is rebased over the edits since, and one the server cannot place is refused, not lost.
func TestSheetEditsRebaseAndBadOnesAreRefused(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, err := s.New(KindSheet, "Budget")
	if err != nil {
		t.Fatal(err)
	}
	set := func(base int64, cell, val string) (int, []byte) {
		return call(t, s, "POST", "/collab/"+i.ID+"/ops", map[string]any{"base": base, "op": sheets.Op{T: "set", Cells: []sheets.SetCell{{C: cell, V: &val}}}})
	}
	if c, b := set(0, "A1", "one"); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	if c, b := set(0, "B1", "two"); c != 200 { // written against revision 0 after revision 1 was committed
		t.Fatalf("rebase %d %s", c, b)
	}
	body := openBody(t, s, i.ID)["body"].(string)
	if !strings.Contains(body, "one") || !strings.Contains(body, "two") {
		t.Fatalf("both edits should be in the sheet: %s", body)
	}
	if c, _ := set(99, "C1", "x"); c != 400 {
		t.Fatalf("an edit from a revision that does not exist should be refused, got %d", c)
	}
	if c, _ := call(t, s, "POST", "/collab/"+i.ID+"/ops", map[string]any{"base": 2, "op": map[string]any{"t": "nonsense"}}); c != 400 {
		t.Fatalf("an edit that means nothing should be refused, got %d", c)
	}
}

// Every format a sheet exports comes out as a real file of that format, and a new sheet needs a place before it saves.
func TestSheetExportsAndNewNeedsAPlace(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, _ := s.New(KindSheet, "Budget")
	if _, err := s.Save(i.ID); !IsNoPath(err) {
		t.Fatalf("a new sheet has no file yet: %v", err)
	}
	for _, f := range []struct{ ext, magic string }{{"xlsx", "PK"}, {"ods", "PK"}, {"csv", ""}, {"tsv", ""}, {"html", ""}, {"pdf", "%PDF"}} {
		p := filepath.Join(dir, "out."+f.ext)
		if _, err := s.ExportTo(i.ID, p); err != nil {
			t.Fatalf("%s: %v", f.ext, err)
		}
		b, _ := os.ReadFile(p)
		if !strings.HasPrefix(string(b), f.magic) || (f.magic == "" && len(b) == 0 && f.ext == "html") {
			t.Fatalf("%s is not a %s file: %.20q", f.ext, f.ext, b)
		}
	}
	if _, err := s.SaveAs(i.ID, filepath.Join(dir, "budget.pdf")); err == nil {
		t.Fatal("a PDF is an export and cannot become the sheet's file")
	}
	if _, err := s.SaveAs(i.ID, filepath.Join(dir, "budget")); err != nil {
		t.Fatalf("a name with no ending takes .xlsx: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "budget.xlsx")); err != nil {
		t.Fatal(err)
	}
}

// A presentation of each kind of file opens, an edit is kept, a save writes it back, and every export is a real file.
func TestDeckOpenEditSaveReopenAndExport(t *testing.T) {
	for _, ext := range []string{"pptx", "odp"} {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			dk := slides.New("Plant floor review")
			var data []byte
			var err error
			if ext == "pptx" {
				data, err = dk.PPTX()
			} else {
				data, err = dk.ODP()
			}
			if err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(dir, "deck."+ext)
			os.WriteFile(p, data, 0o644)
			s, _ := Start(dir)
			defer s.Close()
			i, err := s.Open(p)
			if err != nil || i.Kind != KindDeck {
				t.Fatalf("open: %v %+v", err, i)
			}
			if !strings.Contains(openBody(t, s, i.ID)["body"].(string), "Plant floor review") {
				t.Fatal("the deck did not open with its title")
			}
			notes := "Say hello"
			code, b := call(t, s, "POST", "/collab/"+i.ID+"/ops", map[string]any{"base": 0, "op": slides.Op{T: "s~", ID: "s1", Notes: &notes}})
			if code != 200 {
				t.Fatalf("submit %d %s", code, b)
			}
			if info, _ := s.Info(i.ID); !info.Dirty {
				t.Fatal("an edit should mark the file unsaved")
			}
			if _, err := s.Save(i.ID); err != nil {
				t.Fatal(err)
			}
			s2, _ := Start(dir)
			defer s2.Close()
			j, err := s2.Open(p)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(openBody(t, s2, j.ID)["body"].(string), "Say hello") {
				t.Fatal("the saved file lost the edit")
			}
			for _, e := range []string{"pptx", "odp", "pdf"} {
				out := filepath.Join(dir, "x."+e)
				if _, err := s.ExportTo(i.ID, out); err != nil {
					t.Fatalf("%s: %v", e, err)
				}
				b, _ := os.ReadFile(out)
				if (e == "pdf" && !strings.HasPrefix(string(b), "%PDF")) || (e != "pdf" && !strings.HasPrefix(string(b), "PK")) {
					t.Fatalf("%s is not a %s file", e, e)
				}
			}
		})
	}
}

// The download links of a sheet's page ask for the computer's save window, write the file there and answer with no content.
func TestDownloadLinkWritesWhereTheSaveWindowSays(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	s.Dialogs = fixedDialogs{save: filepath.Join(dir, "chosen.xlsx")}
	i, _ := s.New(KindSheet, "Budget")
	code, _ := call(t, s, "GET", "/sheets/"+i.ID+"/export/xlsx", nil)
	if code != http.StatusNoContent {
		t.Fatalf("want 204, got %d", code)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "chosen.xlsx")); err != nil || !strings.HasPrefix(string(b), "PK") {
		t.Fatalf("no xlsx where the window said: %v", err)
	}
	s.Dialogs = fixedDialogs{}
	if code, _ := call(t, s, "GET", "/sheets/"+i.ID+"/export/csv", nil); code != http.StatusNoContent {
		t.Fatalf("closing the save window should leave the page alone, got %d", code)
	}
}

type fixedDialogs struct{ save string }

func (fixedDialogs) Open(string, []Filter) (string, error)           { return "", nil }
func (f fixedDialogs) Save(string, string, []Filter) (string, error) { return f.save, nil }

// A file of a kind the editors do not open says so plainly, and a sheet that is not a spreadsheet is refused.
func TestUnknownAndBrokenFilesAreRefused(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	bad := filepath.Join(dir, "x.xlsx")
	os.WriteFile(bad, []byte("not a zip"), 0o644)
	if _, err := s.Open(bad); err == nil || !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("a broken .xlsx: %v", err)
	}
	other := filepath.Join(dir, "x.exe")
	os.WriteFile(other, []byte("MZ"), 0o644)
	if _, err := s.Open(other); err == nil {
		t.Fatal("an .exe should not open")
	}
}
