package office

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/patrickryan01/halyard/internal/office/slides"
)

func filePartsOf(t *testing.T, p string) map[string][]byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		d, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = d
	}
	return out
}

// Saving a file back onto itself keeps every part of it the edit did not touch, byte for byte.
func TestSaveBackKeepsThePartsTheEditDidNotTouch(t *testing.T) {
	t.Run("pptx", func(t *testing.T) {
		dir := t.TempDir()
		src, err := os.ReadFile("slides/testdata/office/py.pptx")
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "deck.pptx")
		os.WriteFile(p, src, 0o644)
		before := filePartsOf(t, p)
		s, _ := Start(dir)
		defer s.Close()
		i, err := s.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		notes := "Say hello again"
		if code, b := call(t, s, "POST", "/collab/"+i.ID+"/ops", map[string]any{"base": 0, "op": slides.Op{T: "s~", ID: "s1", Notes: &notes}}); code != 200 {
			t.Fatalf("edit %d %s", code, b)
		}
		if _, err := s.Save(i.ID); err != nil {
			t.Fatal(err)
		}
		after := filePartsOf(t, p)
		if len(after) != len(before) {
			t.Errorf("%d parts before, %d after", len(before), len(after))
		}
		changed := 0
		for n, b := range before {
			if !bytes.Equal(after[n], b) {
				changed++
				t.Logf("changed: %s", n)
			}
		}
		for _, keep := range []string{"ppt/slideMasters/slideMaster1.xml", "ppt/theme/theme1.xml", "ppt/slideLayouts/slideLayout1.xml", "ppt/slideLayouts/slideLayout6.xml", "ppt/slides/slide2.xml", "ppt/slides/slide3.xml", "ppt/slides/slide4.xml", "ppt/media/image1.png", "ppt/presProps.xml", "ppt/tableStyles.xml"} {
			if !bytes.Equal(after[keep], before[keep]) {
				t.Errorf("%s was rewritten", keep)
			}
		}
		if changed > 4 {
			t.Errorf("%d parts changed for one edit", changed)
		}
	})
	t.Run("docx", func(t *testing.T) {
		dir := t.TempDir()
		src, err := os.ReadFile("docexport/testdata/office/py.docx")
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "memo.docx")
		os.WriteFile(p, src, 0o644)
		before := filePartsOf(t, p)
		s, _ := Start(dir)
		defer s.Close()
		i, err := s.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		// the one edit is a word changed in the document as the editor holds it, with its page setup and headers
		code, ob := call(t, s, "GET", "/collab/"+i.ID+"/open", nil)
		var st struct{ Body string }
		_ = json.Unmarshal(ob, &st)
		if code != 200 || !strings.Contains(st.Body, "First line") {
			t.Fatalf("open %d %s", code, ob)
		}
		doc := strings.Replace(st.Body, "First line", "ZEBRA line", 1)
		if code, b := call(t, s, "POST", "/collab/"+i.ID+"/ops", map[string]any{"base": 0, "op": map[string]any{"steps": []any{map[string]any{"stepType": "replace"}}, "doc": json.RawMessage(doc), "client": "t"}}); code != 200 {
			t.Fatalf("edit %d %s", code, b)
		}
		if _, err := s.Save(i.ID); err != nil {
			t.Fatal(err)
		}
		after := filePartsOf(t, p)
		for _, keep := range []string{"word/styles.xml", "word/theme/theme1.xml", "word/fontTable.xml", "word/settings.xml", "word/header1.xml", "word/footer1.xml", "customXml/item1.xml", "docProps/core.xml", "docProps/thumbnail.jpeg"} {
			if !bytes.Equal(after[keep], before[keep]) {
				t.Errorf("%s was rewritten", keep)
			}
		}
		if !bytes.Contains(after["word/document.xml"], []byte("ZEBRA")) {
			t.Error("the edit is not in the saved body")
		}
	})
}
