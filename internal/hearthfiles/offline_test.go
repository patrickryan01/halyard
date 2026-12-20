package hearthfiles

import (
	"bytes"
	"context"
	"os"
	"testing"
)

func TestKeptCopies(t *testing.T) {
	o := &Offline{Dir: t.TempDir()}
	if _, ok := o.KeptFile("a/../b"); ok {
		t.Fatal("a file nobody opened was kept")
	}
	o.KeepFile("a/../b", []byte("%PDF-x"))
	if b, ok := o.KeptFile("a/../b"); !ok || string(b) != "%PDF-x" {
		t.Fatalf("kept file: %q %v", b, ok)
	}
	o.KeepList("files--pdf", []byte(`[1]`))
	if b, ok := o.KeptList("files--pdf"); !ok || string(b) != `[1]` {
		t.Fatal("kept list")
	}
	var none *Offline
	none.KeepFile("x", []byte("y")) // off: no panic, nothing kept
	if _, ok := none.KeptFile("x"); ok {
		t.Fatal("an off cache kept something")
	}
}

// Work done while Hearth is out of reach waits, survives, and goes through once Hearth answers. Against a real Hearth for the part that
// answers; the part that does not is a real closed port.
func TestQueuedWorkGoesWhenHearthIsBack(t *testing.T) {
	url, tok := os.Getenv("HEARTH_LAB_URL"), os.Getenv("HEARTH_LAB_TOKEN")
	if url == "" || tok == "" {
		t.Skip("HEARTH_LAB_URL and HEARTH_LAB_TOKEN not set")
	}
	ctx := context.Background()
	real, _ := New(url, tok)
	dead, _ := New("http://127.0.0.1:1", tok)
	if _, err := dead.Whoami(ctx); !IsUnreachable(err) {
		t.Fatalf("a closed port should read as unreachable: %v", err)
	}
	if _, err := real.Whoami(ctx); IsUnreachable(err) {
		t.Fatal("the lab Hearth is not up")
	}
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	seed, err := real.Upload(ctx, "", "queue seed", "seed.pdf", pdf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = real.Archive(ctx, seed.ID) })

	o := &Offline{Dir: t.TempDir()}
	if _, err := o.Enqueue(Item{Op: "upload", Title: "queued upload", Name: "q.pdf"}, pdf); err != nil {
		t.Fatal(err)
	}
	saved := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("z"), 200)...)
	if _, err := o.Enqueue(Item{Op: "save", FileID: seed.ID, Name: "seed.pdf"}, saved); err != nil {
		t.Fatal(err)
	}
	if n := o.Drain(ctx, dead); n != 0 || len(o.Pending()) != 2 {
		t.Fatalf("with Hearth out of reach nothing may go and nothing may be lost: sent %d, waiting %d", n, len(o.Pending()))
	}
	// a fresh Offline on the same folder still sees the work (a restart)
	o = &Offline{Dir: o.Dir}
	if n := o.Drain(ctx, real); n != 2 || len(o.Pending()) != 0 {
		t.Fatalf("with Hearth back both go: sent %d, waiting %d", n, len(o.Pending()))
	}
	if got, _ := real.Download(ctx, seed.ID); !bytes.Equal(got, saved) {
		t.Fatal("the queued save did not reach Hearth")
	}
	list, _ := real.List(ctx, "", "pdf")
	for _, f := range list {
		if f.Title == "queued upload" {
			_ = real.Archive(ctx, f.ID)
			return
		}
	}
	t.Fatal("the queued upload did not reach Hearth")
}

func TestRefusedWorkIsKeptAndMarked(t *testing.T) {
	url, tok := os.Getenv("HEARTH_LAB_URL"), os.Getenv("HEARTH_LAB_TOKEN")
	if url == "" || tok == "" {
		t.Skip("HEARTH_LAB_URL and HEARTH_LAB_TOKEN not set")
	}
	real, _ := New(url, tok)
	o := &Offline{Dir: t.TempDir()}
	_, _ = o.Enqueue(Item{Op: "upload", Name: "bad.pdf"}, []byte("not a pdf"))
	if n := o.Drain(context.Background(), real); n != 0 {
		t.Fatal("a refused upload counted as sent")
	}
	p := o.Pending()
	if len(p) != 1 || !p[0].Failed || p[0].Error == "" {
		t.Fatalf("a refused upload must stay, marked with the reason: %+v", p)
	}
}
