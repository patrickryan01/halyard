package office

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/patrickryan01/halyard/internal/office/sheets"
)

type saveTo struct{ dir string }

func (d saveTo) Open(string, []Filter) (string, error) { return "", nil }
func (d saveTo) Save(_, name string, _ []Filter) (string, error) {
	return filepath.Join(d.dir, name), nil
}

// A timeline of an open sheet downloads as a picture and a PDF, prints from its page, and publishing says it needs Hearth.
func TestTimelineExportsAndPublishNeedsHearth(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	s.Dialogs = saveTo{dir}
	i, _ := s.New(KindSheet, "Plan")
	g := sheets.New()
	for a, v := range map[string]string{"A1": "Task", "C1": "Start", "D1": "End", "A2": "Ship", "C2": "2026-03-02", "D2": "2026-03-06"} {
		v := v
		if err := g.Apply(sheets.Op{T: "set", Cells: []sheets.SetCell{{C: a, V: &v}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Apply(sheets.Op{T: "tview", ID: "t1", Timeline: &sheets.Timeline{ID: "t1", Name: "Plan", Range: "A1:D2", Title: "A", Start: "C", End: "D"}}); err != nil {
		t.Fatal(err)
	}
	d := s.docs[i.ID]
	d.mu.Lock()
	d.Body = g.String()
	d.mu.Unlock()
	base := "/sheets/" + i.ID + "/timelines/t1"
	for _, f := range []struct{ ext, magic string }{{"svg", "<svg"}, {"pdf", "%PDF"}} {
		if c, _ := call(t, s, "GET", base+"/export/"+f.ext, nil); c != 204 {
			t.Fatalf("%s answered %d", f.ext, c)
		}
		b, _ := os.ReadFile(filepath.Join(dir, "Plan timeline."+f.ext))
		if !strings.HasPrefix(string(b), f.magic) {
			t.Fatalf("%s is not a %s file: %.30q", f.ext, f.ext, b)
		}
	}
	if c, b := call(t, s, "GET", base+"/export/html", nil); c != 200 || !strings.Contains(string(b), "<svg") || !strings.Contains(string(b), "window.print") {
		t.Fatalf("print page %d %.80q", c, b)
	}
	if c, _ := call(t, s, "GET", "/sheets/"+i.ID+"/timelines/nope/export/svg", nil); c != 404 {
		t.Fatalf("unknown timeline answered %d", c)
	}
	if c, b := call(t, s, "POST", base+"/publish", nil); c != 404 || !strings.Contains(string(b), "Hearth") {
		t.Fatalf("publish answered %d %s", c, b)
	}
	if c, b := call(t, s, "GET", "/sheets/"+i.ID+"/notifications/history", nil); c != 200 || !strings.Contains(string(b), "runs") {
		t.Fatalf("history %d %s", c, b)
	}
}
