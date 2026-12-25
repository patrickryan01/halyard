package office

import (
	"html/template"
	"net/http"
	"os"
	"strings"

	"github.com/patrickryan01/halyard/internal/office/sheets"
)

// Timeline views of a sheet: the picture, the PDF and the print page are drawn here from the open file, the same way Hearth's route draws them.
// Publishing to the web and the history of notifications need a sheet kept in Hearth, so those answer that plainly.

var timelinePageTmpl = template.Must(template.New("tlpage").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex,nofollow"><title>{{.Title}}</title>
<style>body{margin:0;font-family:system-ui,sans-serif;background:#fff;color:#111}main{padding:12px;overflow:auto}h1{font-size:18px;margin:0 0 8px}@page{size:landscape;margin:12mm}@media print{main{overflow:visible}}</style></head>
<body><main><h1>{{.Title}}</h1>{{.SVG}}</main><script>window.addEventListener("load",function(){window.print()})</script></body></html>`))

func (s *Server) timelineExport(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	d.mu.Lock()
	body, title, kind := d.Body, d.Title, d.Kind
	d.mu.Unlock()
	if kind != KindSheet {
		writeJSON(w, 404, map[string]string{"error": "no such timeline"})
		return
	}
	g, err := sheets.Parse(body)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "this sheet could not be read"})
		return
	}
	tid, ext := r.PathValue("tid"), strings.ToLower(r.PathValue("ext"))
	var data []byte
	switch ext {
	case "svg", "html":
		data, err = g.TimelineSVGFor(tid)
	case "pdf":
		data, err = g.TimelinePDF(tid)
	default:
		writeJSON(w, 404, map[string]string{"error": "no such format"})
		return
	}
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "no such timeline"})
		return
	}
	if ext == "html" {
		var b strings.Builder
		_ = timelinePageTmpl.Execute(&b, map[string]any{"Title": title, "SVG": template.HTML(data)}) //nolint:gosec // the SVG is written by sheets.TimelineSVGFor, which escapes every cell text
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'")
		h.Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(b.String()))
		return
	}
	if s.Dialogs == nil {
		writeJSON(w, 400, map[string]string{"error": "this window has no save dialog"})
		return
	}
	p, err := s.Dialogs.Save("Export", fileName(title+" timeline", ext), []Filter{{Name: strings.ToUpper(ext) + " file", Pattern: "*." + ext}})
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if p == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if Ext(p) != ext {
		p += "." + ext
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
