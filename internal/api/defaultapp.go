package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/patrickryan01/halyard/internal/defaultapp"
	"github.com/patrickryan01/halyard/pdftools"
)

var localPDFs sync.Map // id -> path of a PDF the program was asked to open

// RegisterPDF notes a PDF file the program was started with (a double click in a file manager) and returns the id the window uses to
// read it. The window reads only files registered here, never a path it names itself.
func RegisterPDF(path string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	localPDFs.Store(id, path)
	return id
}

func (s *Server) defaultAppRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/defaultapp", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, defaultapp.Status()) })
	h("POST /api/defaultapp", call(s, func(ctx context.Context, in struct{}) (any, error) { return defaultapp.Apply() }))
	// The PDF editor's save of a signed file: the body is the file as it was opened, then the file as the editor saved it, and n is how long the first is. A save that
	// would void a signature, or that lands inside a signed field, is refused here with the words to show.
	h("POST /api/office/pdfcheck", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512<<20))
		if err != nil {
			fail(w, 400, err)
			return
		}
		n, err := strconv.Atoi(r.URL.Query().Get("n"))
		if err != nil || n < 0 || n > len(b) {
			fail(w, 400, errors.New("the PDF check needs the length of the original file"))
			return
		}
		if err := pdftools.VerifyEdit(b[:n], b[n:]); err != nil {
			fail(w, 409, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	h("GET /api/office/localpdf", func(w http.ResponseWriter, r *http.Request) {
		p, ok := localPDFs.Load(r.URL.Query().Get("id"))
		if !ok {
			fail(w, 404, errors.New("that PDF is not open"))
			return
		}
		log.Printf("the page read the PDF %s", filepath.Base(p.(string)))
		w.Header().Set("Content-Type", "application/pdf")
		http.ServeFile(w, r, p.(string))
	})
}
