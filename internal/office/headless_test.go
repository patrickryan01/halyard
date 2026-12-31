package office

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHeadlessDocument(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "plan.docx")
	if err := CreateFile(p, NewSpec{Title: "Plan", Markdown: "# Plan\n\nShip on Friday.\n\n- one\n- two\n"}); err != nil {
		t.Fatal(err)
	}
	if err := CreateFile(p, NewSpec{}); err == nil {
		t.Fatal("create replaced a file")
	}
	v, err := ReadFile(p)
	if err != nil || !strings.Contains(v.Markdown, "Ship on Friday") || !strings.Contains(v.Markdown, "one") {
		t.Fatalf("read: %v %+v", err, v)
	}
	if _, err := EditFile(p, EditSpec{Replace: []Replace{{Find: "Friday", With: "Monday"}}, AppendMarkdown: "## Risks\n\nWeather."}); err != nil {
		t.Fatal(err)
	}
	v, _ = ReadFile(p)
	if !strings.Contains(v.Markdown, "Ship on Monday") || !strings.Contains(v.Markdown, "Risks") || strings.Contains(v.Markdown, "Friday") {
		t.Fatalf("after edit: %s", v.Markdown)
	}
	if _, err := EditFile(p, EditSpec{Replace: []Replace{{Find: "absent", With: "x"}}}); err == nil {
		t.Fatal("a replace of text that is not there said it worked")
	}
	out, err := ExportFile(p, "pdf", "")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); len(b) < 200 || string(b[:4]) != "%PDF" {
		t.Fatalf("export is not a pdf: %q", out)
	}
	fs, err := ListFiles(d, false, 10)
	if err != nil || len(fs) != 2 {
		t.Fatalf("list: %v %+v", err, fs)
	}
	if _, err := ExportFile(p, "docx", p); err == nil {
		t.Fatal("export replaced the original")
	}
}

func TestHeadlessSheet(t *testing.T) {
	p := filepath.Join(t.TempDir(), "b.xlsx")
	if err := CreateFile(p, NewSpec{Rows: [][]string{{"item", "cost"}, {"a", "2"}, {"b", "3"}, {"total", "=SUM(B2:B3)"}}}); err != nil {
		t.Fatal(err)
	}
	v, err := ReadFile(p)
	if err != nil || len(v.Tabs) != 1 || !strings.Contains(v.Tabs[0].CSV, "total,5") || v.Tabs[0].Formulas["B4"] != "=SUM(B2:B3)" {
		t.Fatalf("read: %v %+v", err, v)
	}
	if _, err := EditFile(p, EditSpec{SetCells: []CellSet{{Cell: "B2", Value: "10"}}, AppendRows: [][]string{{"c", "4"}}, AddTab: "Notes"}); err != nil {
		t.Fatal(err)
	}
	v, _ = ReadFile(p)
	if len(v.Tabs) != 2 || !strings.Contains(v.Tabs[0].CSV, "total,13") || !strings.Contains(v.Tabs[0].CSV, "c,4") {
		t.Fatalf("after edit: %+v", v.Tabs)
	}
	if _, err := EditFile(p, EditSpec{SetCells: []CellSet{{Tab: "Notes", Cell: "A1", Value: "hello"}}}); err != nil {
		t.Fatal(err)
	}
	v, _ = ReadFile(p)
	if !strings.Contains(v.Tabs[1].CSV, "hello") {
		t.Fatalf("tab edit: %+v", v.Tabs[1])
	}
	if out, err := ExportFile(p, "csv", ""); err != nil {
		t.Fatal(err)
	} else if b, _ := os.ReadFile(out); !strings.Contains(string(b), "total,13") {
		t.Fatalf("csv export: %s", b)
	}
}

func TestHeadlessDeck(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.pptx")
	if err := CreateFile(p, NewSpec{Title: "Q1", Slides: []SlideSpec{{Title: "Q1 review"}, {Title: "Numbers", Bullets: []string{"up 4 percent", "costs flat"}, Notes: "say it slowly"}}}); err != nil {
		t.Fatal(err)
	}
	v, err := ReadFile(p)
	if err != nil || len(v.Slides) != 2 || v.Slides[1].Notes != "say it slowly" || len(v.Slides[1].Texts) != 2 {
		t.Fatalf("read: %v %+v", err, v)
	}
	if _, err := EditFile(p, EditSpec{AddSlides: []SlideSpec{{Title: "Next", Bullets: []string{"hire"}}}, SetSlideText: []SlideText{{Slide: 2, Find: "up 4 percent", With: "up 6 percent"}}, SetNotes: []SlideNotes{{Slide: 1, Notes: "welcome"}}}); err != nil {
		t.Fatal(err)
	}
	v, _ = ReadFile(p)
	if len(v.Slides) != 3 || !strings.Contains(strings.Join(v.Slides[1].Texts, "|"), "up 6 percent") || v.Slides[0].Notes != "welcome" {
		t.Fatalf("after edit: %+v", v.Slides)
	}
	if _, err := EditFile(p, EditSpec{DeleteSlides: []int{3}}); err != nil {
		t.Fatal(err)
	}
	if v, _ = ReadFile(p); len(v.Slides) != 2 {
		t.Fatalf("delete: %+v", v.Slides)
	}
}
