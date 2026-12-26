package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"sync"

	"github.com/patrickryan01/halyard/internal/defaultapp"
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
	h("GET /api/office/localpdf", func(w http.ResponseWriter, r *http.Request) {
		p, ok := localPDFs.Load(r.URL.Query().Get("id"))
		if !ok {
			fail(w, 404, errors.New("that PDF is not open"))
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		http.ServeFile(w, r, p.(string))
	})
}
