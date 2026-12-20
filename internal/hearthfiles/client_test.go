package hearthfiles

import (
	"bytes"
	"context"
	"os"
	"testing"
)

// Against a real Hearth (a lab one): HEARTH_LAB_URL and HEARTH_LAB_TOKEN, the token of a super admin. Without them it is skipped, as the
// lab mail tests are without their host.
func TestAgainstARealHearth(t *testing.T) {
	url, tok := os.Getenv("HEARTH_LAB_URL"), os.Getenv("HEARTH_LAB_TOKEN")
	if url == "" || tok == "" {
		t.Skip("HEARTH_LAB_URL and HEARTH_LAB_TOKEN not set")
	}
	ctx := context.Background()
	c, err := New(url, tok)
	if err != nil {
		t.Fatal(err)
	}
	who, err := c.Whoami(ctx)
	if err != nil || who.Name == "" {
		t.Fatalf("whoami: %v %+v", err, who)
	}
	bad, _ := New(url, "nope")
	if _, err := bad.Whoami(ctx); err == nil {
		t.Fatal("a wrong token was accepted")
	}
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	f, err := c.Upload(ctx, "", "client test", "t.pdf", pdf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Archive(ctx, f.ID) })
	got, err := c.Download(ctx, f.ID)
	if err != nil || !bytes.Equal(got, pdf) {
		t.Fatalf("download: %v %q", err, got)
	}
	pdf2 := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("y"), 300)...)
	if err := c.Save(ctx, f.ID, "t.pdf", pdf2); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.Download(ctx, f.ID); !bytes.Equal(got, pdf2) {
		t.Fatal("the saved bytes did not come back")
	}
	if _, err := c.Upload(ctx, "", "", "x.pdf", []byte("not a pdf")); err == nil {
		t.Fatal("a non-PDF was accepted")
	}
	list, err := c.List(ctx, "", "pdf")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range list {
		if x.ID == f.ID && x.Author == who.Name && x.Size == int64(len(pdf2)) {
			found = true
		}
	}
	if !found {
		t.Fatalf("the list did not show the file with its author and size: %+v", list)
	}
	if err := c.Rename(ctx, f.ID, "renamed"); err != nil {
		t.Fatal(err)
	}
	if g, _ := c.Get(ctx, f.ID); g.Title != "renamed" {
		t.Fatalf("rename: %+v", g)
	}
	if err := c.Archive(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Download(ctx, f.ID); err == nil {
		t.Fatal("an archived file still downloads")
	}
}

func TestNewRefusesBadInput(t *testing.T) {
	if _, err := New("hearth.example.com", "x"); err == nil {
		t.Error("an address with no scheme was accepted")
	}
	if _, err := New("https://hearth.example.com", " "); err == nil {
		t.Error("an empty token was accepted")
	}
}
