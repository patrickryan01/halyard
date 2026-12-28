package api

import (
	"net/http"

	"github.com/patrickryan01/halyard/internal/about"
)

// aboutRoutes serves the About screen: the version, the license and every bundled third party notice, read from the files the build carries.
// The version is the one stamped into this build, so the screen can never say something the program is not.
func (s *Server) aboutRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/about", func(w http.ResponseWriter, r *http.Request) {
		in, err := about.Get(r.URL.Query().Get("platform"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, in)
	})
	h("GET /api/about/license", func(w http.ResponseWriter, r *http.Request) {
		t, err := about.License()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]string{"name": about.LicenseName, "text": t})
	})
	h("GET /api/about/notice", func(w http.ResponseWriter, r *http.Request) {
		c, t, err := about.Notice(r.URL.Query().Get("platform"), r.URL.Query().Get("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{"component": c, "text": t})
	})
}
