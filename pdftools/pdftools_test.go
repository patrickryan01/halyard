package pdftools

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"testing"
)

func solid(w, h int, c color.Color) image.Image {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, c)
		}
	}
	return m
}

func TestScanThenSign(t *testing.T) {
	var pages [][]byte
	for i := 0; i < 3; i++ {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, solid(600, 800, color.White), nil); err != nil {
			t.Fatal(err)
		}
		pages = append(pages, b.Bytes())
	}
	pdf, err := FromImages(pages)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := PageCount(pdf); err != nil || n != 3 {
		t.Fatalf("pages %d %v", n, err)
	}
	var sig bytes.Buffer
	_ = png.Encode(&sig, solid(300, 100, color.Black))
	out, err := Stamp(pdf, 2, sig.Bytes(), 0.2, 0.7, 0.4, 0.1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 1000 || !bytes.HasPrefix(out, []byte("%PDF")) {
		t.Fatalf("no pdf %d %d %q", len(out), len(pdf), out[:min(8, len(out))])
	}
	if n, _ := PageCount(out); n != 3 {
		t.Fatalf("signed pages %d", n)
	}
	if _, err := Stamp(pdf, 9, sig.Bytes(), 0, 0, .1, .1, 0); err == nil {
		t.Fatal("page 9 accepted")
	}
	t.Logf("scan %d bytes, signed %d bytes", len(pdf), len(out))
	// write for a visual check when asked
	if p := testOut; p != "" {
		writeFile(p, out)
	}
}

// A phone app has no user config directory, and pdfcpu must not try to make one (it aborted the app until this test).
func TestNoConfigFolderIsMade(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	var b bytes.Buffer
	_ = jpeg.Encode(&b, solid(100, 100, color.White), nil)
	if _, err := FromImages([][]byte{b.Bytes()}); err != nil {
		t.Fatal(err)
	}
	if es, _ := os.ReadDir(home); len(es) != 0 {
		t.Fatalf("pdfcpu made %d entries under the config directory", len(es))
	}
}
