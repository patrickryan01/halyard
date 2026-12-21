package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A file manager hands a file to the program as a path or as a file address, and every kind of document the editors open is taken.
func TestFileArgsTakeEveryKindOfFileAsPathOrAddress(t *testing.T) {
	dir := t.TempDir()
	var want []string
	for _, n := range []string{"a.docx", "b.xlsx", "c.pptx", "d.ods", "e.csv", "f.md"} {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		want = append(want, p)
	}
	skipped := filepath.Join(dir, "g.exe")
	os.WriteFile(skipped, []byte("x"), 0o644)
	args := []string{"--flag", "mailto:a@b.example", skipped, want[0], "file://" + want[1], want[2], want[3], want[4], want[5], filepath.Join(dir, "missing.docx")}
	got := fileArgs(args)
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("arg %d: got %s, want %s", i, got[i], want[i])
		}
	}
}
