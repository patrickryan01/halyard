package hearthfiles

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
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

// The attached files come with their author and what they hang on, and an older Hearth that has no such route means none, not a failure.
func TestAttachedFilesListAndOldHearth(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/files/attached", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{"files":[{"id":"f1","filename":"belt.png","content_type":"image/png","size":2048,"author":"Ada Admin","created_at":"2026-12-20T10:00:00Z","space_id":"s1","parent":{"id":"d1","title":"Replace the belt","kind":"task"}}]}`))
	})
	mux.HandleFunc("GET /api/v1/documents/d1/attachments/f1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("PNGDATA"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := New(srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.ListAttached(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("list: %v %+v", err, got)
	}
	if a := got[0]; a.Filename != "belt.png" || a.Author != "Ada Admin" || a.Parent.Title != "Replace the belt" || a.Parent.Kind != "task" || a.SpaceID != "s1" || a.Size != 2048 {
		t.Fatalf("fields lost: %+v", a)
	}
	b, ct, err := c.Attachment(context.Background(), "d1", "f1")
	if err != nil || string(b) != "PNGDATA" || ct != "image/png" {
		t.Fatalf("attachment: %v %q %q", err, b, ct)
	}
	old := httptest.NewServer(http.NewServeMux())
	defer old.Close()
	oc, _ := New(old.URL, "tok")
	if got, err := oc.ListAttached(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("an older Hearth should list none without an error: %v %v", err, got)
	}
}

func TestDiscardEmptyAsksHearthAndToleratesAnOldOne(t *testing.T) {
	var asked string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/documents/d1/discard-empty", func(w http.ResponseWriter, r *http.Request) {
		asked = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"discarded":true}`))
	})
	mux.HandleFunc("POST /api/v1/documents/d2/discard-empty", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"discarded":false}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, _ := New(srv.URL, "tok")
	ctx := context.Background()
	if ok, err := c.DiscardEmpty(ctx, "d1"); err != nil || !ok || asked != "Bearer tok" {
		t.Fatalf("empty file: %v %v %q", ok, err, asked)
	}
	if ok, err := c.DiscardEmpty(ctx, "d2"); err != nil || ok {
		t.Fatalf("a file with content must be kept: %v %v", ok, err)
	}
	// a Hearth from before this route answers not found: nothing is discarded and nothing fails
	if ok, err := c.DiscardEmpty(ctx, "d3"); err != nil || ok {
		t.Fatalf("an older Hearth: %v %v", ok, err)
	}
}

// The Files right-click menu: what Hearth says a person may do, sharing and unsharing, and a PDF drawn by Hearth.
func TestFileMenuShareAndPDF(t *testing.T) {
	var gotPath, gotBody, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.Method+" "+r.URL.Path, r.Header.Get("Authorization")
		b := new(bytes.Buffer)
		_, _ = b.ReadFrom(r.Body)
		gotBody = b.String()
		switch r.URL.Path {
		case "/files/menu/d1":
			_, _ = w.Write([]byte(`{"id":"d1","title":"Quote","kind":"doc","rename":true,"move":false,"share":true,"guests":null,"people":[{"id":"p1","name":"Ana"}]}`))
		case "/files/menu/d1/share", "/files/menu/d1/unshare":
			_, _ = w.Write([]byte(`{}`))
		case "/documents/d1/export/pdf":
			_, _ = w.Write([]byte("%PDF-1.7\nbody"))
		case "/sheets/s1/export/pdf":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>editor</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := New(srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	m, err := c.Menu(ctx, "d1")
	if err != nil || !m.Rename || m.Move || !m.Share || len(m.People) != 1 || m.Guests == nil || m.Spaces == nil {
		t.Fatalf("menu = %+v %v", m, err)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("the menu was asked for without the token: %q", gotAuth)
	}
	if err := c.Share(ctx, "d1", "p1", "edit", "2027-01-31"); err != nil || gotPath != "POST /files/menu/d1/share" || gotBody != `{"expires":"2027-01-31","level":"edit","person":"p1"}` {
		t.Fatalf("share = %v %q %q", err, gotPath, gotBody)
	}
	if err := c.Unshare(ctx, "d1", "p1"); err != nil || gotPath != "POST /files/menu/d1/unshare" {
		t.Fatalf("unshare = %v %q", err, gotPath)
	}
	if b, err := c.ExportPDF(ctx, "doc", "d1"); err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("pdf = %q %v", b, err)
	}
	// Hearth answered with its editor page instead of a PDF: the person is told what to do, not handed a broken file.
	if _, err := c.ExportPDF(ctx, "sheet", "s1"); err != ErrNoPDF {
		t.Fatalf("a page was taken for a PDF: %v", err)
	}
	if _, err := c.ExportPDF(ctx, "note", "x"); err != ErrNoPDF {
		t.Fatalf("an unknown kind was exported: %v", err)
	}
	if _, err := c.Menu(ctx, "missing"); err != ErrNotFound {
		t.Fatalf("a missing file's menu = %v", err)
	}
}
