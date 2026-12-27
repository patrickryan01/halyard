package office

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed static
var staticFS embed.FS

// Filter names one kind of file in an open or save dialog.
type Filter struct {
	Name    string
	Pattern string // "*.docx;*.odt"
}

// Dialogs are the computer's own open and save windows. The window of the app provides them; nothing here can show one.
type Dialogs interface {
	// Open asks for one file and returns its path, or "" when the person closed the window.
	Open(title string, filters []Filter) (string, error)
	// Save asks where to put a file and returns the path, or "" when the person closed the window.
	Save(title, name string, filters []Filter) (string, error)
}

// Server is the loopback address the editors are drawn from, and the files open in them.
type Server struct {
	Dialogs Dialogs
	// Debug names a file that every request the editors make is written to, one line each (used to learn what an editor asks for).
	Debug string
	// AutosaveDelay is how long an edit to a file on disk waits before it is saved (a minute when zero).
	AutosaveDelay time.Duration

	prefs   *prefs
	scripts *scriptSvc
	mu      sync.Mutex
	docs    map[string]*Doc
	tickets map[string]time.Time
	srv     *http.Server
	Addr    string // 127.0.0.1:port
	dbg     *os.File
}

// Start opens the listener. dir is the app's data folder, where the person's dictionary and building blocks are kept (empty keeps them for this run only). Close stops it.
func Start(dir string) (*Server, error) {
	s := &Server{docs: map[string]*Doc{}, tickets: map[string]time.Time{}, prefs: loadPrefs(dir)}
	s.scripts = newScriptSvc(s, dir)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s.Addr = ln.Addr().String()
	s.srv = &http.Server{Handler: s.handler(), ReadHeaderTimeout: 15 * time.Second}
	go s.srv.Serve(ln)
	return s, nil
}

// Close stops the listener.
func (s *Server) Close() error {
	s.scripts.close()
	for _, d := range s.openDocs() {
		d.stopAutosave()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.srv.Shutdown(ctx)
}

// Open reads a file and makes it an open document. A file that is already open is not read again.
func (s *Server) Open(p string) (Info, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return Info{}, err
	}
	s.mu.Lock()
	for _, d := range s.docs {
		if d.Path == abs {
			s.mu.Unlock()
			return d.Info(), nil
		}
	}
	s.mu.Unlock()
	d, err := openDoc(abs)
	if err != nil {
		return Info{}, err
	}
	s.mu.Lock()
	d.svc = s.scripts
	s.docs[d.ID] = d
	s.mu.Unlock()
	return d.Info(), nil
}

// New makes a blank document that has no file yet.
func (s *Server) New(kind, title string) (Info, error) {
	var d *Doc
	switch kind {
	case KindDoc:
		d = newDoc(title)
	case KindSheet:
		d = newSheet(title)
	case KindDeck:
		d = newDeck(title)
	default:
		return Info{}, errors.New("that kind of file cannot be made here")
	}
	s.mu.Lock()
	d.svc = s.scripts
	s.docs[d.ID] = d
	s.mu.Unlock()
	return d.Info(), nil
}

// Close ends an open document in the window; its file is untouched.
func (s *Server) Forget(id string) {
	s.mu.Lock()
	d := s.docs[id]
	delete(s.docs, id)
	s.mu.Unlock()
	if d != nil {
		d.stopAutosave()
	}
}

func (s *Server) doc(id string) *Doc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.docs[id]
}

// Info describes an open document.
func (s *Server) Info(id string) (Info, bool) {
	d := s.doc(id)
	if d == nil {
		return Info{}, false
	}
	return d.Info(), true
}

// URL is the address that draws one open document as an editor on its own. It carries a secret that works once.
func (s *Server) URL(id string) (string, error) {
	d := s.doc(id)
	if d == nil {
		return "", errors.New("that file is not open")
	}
	base := "/write/"
	switch d.Kind {
	case KindSheet:
		base = "/sheets/"
	case KindDeck:
		base = "/slides/"
	}
	return "http://" + s.Addr + base + id + "?embed=1&halyard=" + s.ticket(), nil
}

func (s *Server) ticket() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	t := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, exp := range s.tickets {
		if now.After(exp) {
			delete(s.tickets, k)
		}
	}
	s.tickets[t] = now.Add(2 * time.Minute)
	return t
}

func (s *Server) spend(t string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.tickets[t]
	delete(s.tickets, t)
	return ok && time.Now().Before(exp)
}

// Save writes the document to the file it came from. A new document has no file, so the caller asks for a place first (SaveAs).
func (s *Server) Save(id string) (Info, error) {
	d := s.doc(id)
	if d == nil {
		return Info{}, errors.New("that file is not open")
	}
	d.mu.Lock()
	p := d.Path
	d.mu.Unlock()
	if p == "" {
		return Info{}, errNoPath
	}
	return s.write(d, p, Ext(p), true)
}

var errNoPath = errors.New("this document has not been saved anywhere yet")

// IsNoPath reports whether a Save failed because the document has no file yet.
func IsNoPath(err error) bool { return errors.Is(err, errNoPath) }

// SaveAs writes the document to a new place and makes that place its file.
func (s *Server) SaveAs(id, p string) (Info, error) {
	d := s.doc(id)
	if d == nil {
		return Info{}, errors.New("that file is not open")
	}
	if Ext(p) == "" {
		p += "." + defaultExt(d.Kind)
	}
	if !contains(writableFor(d.Kind), Ext(p)) {
		return Info{}, fmt.Errorf("a .%s file cannot be saved here", Ext(p))
	}
	if Ext(p) == "pdf" || Ext(p) == "epub" || Ext(p) == "html" && d.Kind == KindSheet {
		return Info{}, errors.New("a PDF, EPUB or web page is an export: it cannot be opened for editing again, so use Export")
	}
	return s.write(d, p, Ext(p), true)
}

// ExportTo writes the document in a format at a path and leaves the document's own file as it is.
func (s *Server) ExportTo(id, p string) (Info, error) { return s.exportBody(id, p, "") }

// exportBody is ExportTo for the document as the editor shows it now, which is a step ahead of the saved one while a key is still on its way.
func (s *Server) exportBody(id, p, body string) (Info, error) {
	d := s.doc(id)
	if d == nil {
		return Info{}, errors.New("that file is not open")
	}
	if body != "" {
		return s.writeBody(d, p, Ext(p), false, body)
	}
	return s.write(d, p, Ext(p), false)
}

func (s *Server) write(d *Doc, p, format string, becomes bool) (Info, error) {
	return s.writeBody(d, p, format, becomes, "")
}

func (s *Server) writeBody(d *Doc, p, format string, becomes bool, body string) (Info, error) {
	d.mu.Lock()
	rev, from := d.Rev, d.Path
	if body == "" {
		body = d.Body
	}
	d.mu.Unlock()
	// a save back onto the file the document was opened from keeps every part of that file the edit did not touch
	var cur []byte
	if from != "" && p == from && Ext(p) == format {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() <= maxFile {
			cur, _ = os.ReadFile(p)
		}
	}
	out, _, err := d.render(body, format, cur)
	if err != nil {
		return Info{}, err
	}
	if err := writeFile(p, out); err != nil {
		return Info{}, err
	}
	d.mu.Lock()
	if becomes {
		oldKey := keyFor(d.Path, d.ID)
		defer func() { d.svcRekey(oldKey, p) }()
		d.Path = p
		if d.Rev == rev {
			d.Dirty = false
			d.saved = parseBody(body)
		}
		d.Title = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	}
	d.mu.Unlock()
	return d.Info(), nil
}

// Dialog helpers for the window's File menu.

// Filters for an open or save window.
func Filters(kind string) []Filter {
	switch kind {
	case KindSheet:
		return []Filter{{Name: "Sheets", Pattern: pattern(ReadableSheets)}}
	case KindDeck:
		return []Filter{{Name: "Presentations", Pattern: pattern(ReadableDecks)}}
	}
	return []Filter{
		{Name: "Documents", Pattern: "*.docx;*.odt;*.rtf;*.md;*.txt;*.html;*.epub;*.pdf"},
	}
}

func defaultExt(kind string) string {
	switch kind {
	case KindSheet:
		return "xlsx"
	case KindDeck:
		return "pptx"
	}
	return "docx"
}

func writableFor(kind string) []string {
	switch kind {
	case KindSheet:
		return WritableSheets
	case KindDeck:
		return WritableDecks
	}
	return Writable
}

func contains(l []string, e string) bool {
	for _, x := range l {
		if x == e {
			return true
		}
	}
	return false
}

// saveFilters are the formats the save window offers for a kind: the ones a file can be opened from again.
func saveFilters(kind string) []Filter {
	switch kind {
	case KindSheet:
		return []Filter{{Name: "Excel workbook (.xlsx)", Pattern: "*.xlsx"}, {Name: "OpenDocument spreadsheet (.ods)", Pattern: "*.ods"}, {Name: "Comma separated (.csv)", Pattern: "*.csv"}, {Name: "Tab separated (.tsv)", Pattern: "*.tsv"}}
	case KindDeck:
		return []Filter{{Name: "PowerPoint presentation (.pptx)", Pattern: "*.pptx"}, {Name: "OpenDocument presentation (.odp)", Pattern: "*.odp"}}
	}
	return []Filter{
		{Name: "Word document (.docx)", Pattern: "*.docx"}, {Name: "OpenDocument text (.odt)", Pattern: "*.odt"}, {Name: "Rich Text (.rtf)", Pattern: "*.rtf"},
		{Name: "Markdown (.md)", Pattern: "*.md"}, {Name: "Plain text (.txt)", Pattern: "*.txt"}, {Name: "Web page (.html)", Pattern: "*.html"}}
}

// ---- HTTP ----

func (s *Server) debugf(format string, a ...any) {
	if s.Debug == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dbg == nil {
		f, err := os.OpenFile(s.Debug, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return
		}
		s.dbg = f
	}
	fmt.Fprintf(s.dbg, format+"\n", a...)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(staticFS, "static")
	files := http.FileServerFS(static)
	serveStatic := func(w http.ResponseWriter, r *http.Request) {
		// /static/<version>/<file> and /static/<file> are the same files: the version in the address is only there for a cache.
		p := strings.TrimPrefix(r.URL.Path, "/static/")
		if i := strings.Index(p, "/"); i > 0 && !strings.Contains(p[:i], ".") && p[:i] != "katex" && p[:i] != "spell" && p[:i] != "fonts" {
			p = p[i+1:]
		}
		w.Header().Set("Cache-Control", "no-cache")
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + p
		files.ServeHTTP(w, r2)
	}
	mux.HandleFunc("GET /static/", serveStatic)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { r.URL.Path = "/static/favicon.ico"; serveStatic(w, r) })
	mux.HandleFunc("GET /write/{id}", s.page)
	// Sheets and Slides: the same page, title, export and outside-the-file routes Hearth's pages call
	mux.HandleFunc("GET /sheets/{id}", s.editorPage)
	mux.HandleFunc("POST /sheets/{id}/title", s.rename)
	mux.HandleFunc("GET /sheets/{id}/export/{ext}", s.exportGet)
	mux.HandleFunc("POST /sheets/{id}/imports", s.sheetImports)
	mux.HandleFunc("GET /sheets/{id}/image", s.sheetImage)
	mux.HandleFunc("GET /script-frame/{fid}", s.getScriptFrame)
	mux.HandleFunc("GET /scripts/{id}", s.getScripts)
	mux.HandleFunc("PUT /scripts/{id}", s.putScripts)
	mux.HandleFunc("POST /scripts/{id}/run", s.postScriptRun)
	mux.HandleFunc("POST /scripts/{id}/grants", s.postScriptGrants)
	mux.HandleFunc("GET /scripts/{id}/runs", s.getScriptRuns)
	mux.HandleFunc("GET /scripts/{id}/triggers", s.getScriptTriggers)
	mux.HandleFunc("POST /scripts/{id}/triggers", s.postScriptTrigger)
	mux.HandleFunc("DELETE /scripts/{id}/triggers/{tid}", s.deleteScriptTrigger)
	mux.HandleFunc("POST /scripts/{id}/event", s.postScriptEvent)
	mux.HandleFunc("GET /addons", s.getAddons)
	mux.HandleFunc("POST /addons", s.postAddon)
	mux.HandleFunc("DELETE /addons/{aid}", s.deleteAddon)
	mux.HandleFunc("POST /addons/{aid}/install", s.postAddonInstall)
	mux.HandleFunc("DELETE /addons/{aid}/install", s.deleteAddonInstall)
	mux.HandleFunc("GET /sheets/{id}/history", emptyJSON(map[string]any{"entries": []any{}, "kept": 0}))
	mux.HandleFunc("GET /sheets/{id}/notifications/history", emptyJSON(map[string]any{"runs": []any{}, "days": 30}))
	mux.HandleFunc("GET /sheets/{id}/timelines/{tid}/export/{ext}", s.timelineExport)
	mux.HandleFunc("GET /sheets/{id}/timelines/{tid}/publish", emptyJSON(map[string]any{"published": false, "canManage": false}))
	mux.HandleFunc("POST /sheets/{id}/timelines/{tid}/publish", notOffline("publishing needs the sheet kept in Hearth"))
	mux.HandleFunc("POST /sheets/{id}/timelines/{tid}/unpublish", notOffline("publishing needs the sheet kept in Hearth"))
	mux.HandleFunc("GET /slides/{id}", s.editorPage)
	mux.HandleFunc("POST /slides/{id}/title", s.rename)
	mux.HandleFunc("GET /slides/{id}/export/{ext}", s.exportGet)
	mux.HandleFunc("GET /slides/{id}/image-files", emptyJSON(map[string]any{"files": []any{}}))
	mux.HandleFunc("GET /slides/{id}/qa", notOffline("audience questions need a presentation published from Hearth"))
	mux.HandleFunc("POST /slides/{id}/qa", notOffline("audience questions need a presentation published from Hearth"))
	mux.HandleFunc("POST /slides/{id}/qa/{act}", notOffline("audience questions need a presentation published from Hearth"))
	mux.HandleFunc("POST /write/{id}/title", s.rename)
	mux.HandleFunc("GET /collab/{id}/open", s.collabOpen)
	mux.HandleFunc("GET /collab/{id}/ops", s.collabOps)
	mux.HandleFunc("POST /collab/{id}/ops", s.collabSubmit)
	mux.HandleFunc("POST /collab/{id}/presence", s.collabPresence)
	mux.HandleFunc("POST /collab/{id}/convert", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "this document is already open for editing", "reload": "1"})
	})
	mux.HandleFunc("GET /documents/{id}/last-edit", s.lastEdit)
	mux.HandleFunc("GET /documents/{id}/esign.json", emptyJSON(map[string]any{"request": nil}))
	mux.HandleFunc("POST /documents/{id}/export/{format}", s.export)
	mux.HandleFunc("GET /documents/{id}/export/{format}", s.export)
	mux.HandleFunc("POST /documents/{id}/files", s.upload)
	mux.HandleFunc("GET /documents/{id}/files/{fid}", s.file)
	mux.HandleFunc("GET /events", s.events)
	mux.HandleFunc("GET /dictionary.json", s.getDictionary)
	mux.HandleFunc("POST /dictionary", s.postDictionary)
	mux.HandleFunc("GET /doc-blocks.json", s.getBlocks)
	mux.HandleFunc("POST /doc-blocks", s.postBlock)
	mux.HandleFunc("POST /doc-blocks/{id}/remove", s.removeBlock)
	mux.HandleFunc("GET /comments/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"comments": []any{}, "me": "local", "people": []any{}})
	})
	// the window's own controls for the open file (local.js)
	mux.HandleFunc("POST /local/{id}/save", s.localSave)
	mux.HandleFunc("POST /local/{id}/saveas", s.localSaveAs)
	mux.HandleFunc("POST /local/{id}/export/{format}", s.localExport)
	mux.HandleFunc("POST /local/open", s.localOpen)
	mux.HandleFunc("GET /local/{id}/info", func(w http.ResponseWriter, r *http.Request) {
		if i, ok := s.Info(r.PathValue("id")); ok {
			writeJSON(w, 200, i)
			return
		}
		writeJSON(w, 404, map[string]string{"error": "that file is not open"})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.debugf("404 %s %s", r.Method, r.URL.RequestURI())
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not available offline"})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "127.0.0.1" {
			http.Error(w, "bad host", http.StatusForbidden)
			return
		}
		// the same rule as the Hearth door: the secret in the frame's address works once, and every later request is one the browser itself labels same-origin
		q := r.URL.Query().Get("halyard")
		if !(q != "" && s.spend(q)) && r.Header.Get("Sec-Fetch-Site") != "same-origin" && !strings.HasPrefix(r.URL.Path, "/static/") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "frame-ancestors wails://wails http://wails.localhost")
		s.debugf("%s %s", r.Method, r.URL.RequestURI())
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) pathDoc(w http.ResponseWriter, r *http.Request) *Doc {
	d := s.doc(r.PathValue("id"))
	if d == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such document"})
	}
	return d
}

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	d.mu.Lock()
	data := map[string]any{"ID": d.ID, "Title": d.Title, "Path": d.Path}
	d.mu.Unlock()
	_ = pageTmpl.Execute(w, data)
}

func (s *Server) collabOpen(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	d.mu.Lock()
	format := "rich"
	if d.Kind != KindDoc {
		format = "plain"
	}
	st := map[string]any{"kind": d.Kind, "format": format, "body": d.Body, "rev": d.Rev, "title": d.Title, "version": d.Version}
	d.mu.Unlock()
	writeJSON(w, 200, st)
}

func (s *Server) collabOps(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	d.mu.Lock()
	ops := []Logged{}
	for _, l := range d.log {
		if l.Rev > since {
			ops = append(ops, l)
		}
	}
	d.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ops": ops, "me": "local"})
}

func (s *Server) collabSubmit(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	if d.Kind != KindDoc {
		s.submitOther(w, r, d)
		return
	}
	var in struct {
		Base int64           `json:"base"`
		Op   json.RawMessage `json:"op"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&in); err != nil || len(in.Op) == 0 {
		writeJSON(w, 400, map[string]string{"error": "malformed edit"})
		return
	}
	var op struct {
		Steps  []json.RawMessage `json:"steps"`
		Doc    json.RawMessage   `json:"doc"`
		Client string            `json:"client"`
	}
	if err := json.Unmarshal(in.Op, &op); err != nil || len(op.Steps) == 0 {
		writeJSON(w, 400, map[string]string{"error": "that edit has no steps"})
		return
	}
	var top struct {
		Type string `json:"type"`
	}
	if len(op.Doc) == 0 || json.Unmarshal(op.Doc, &top) != nil || top.Type != "doc" {
		writeJSON(w, 400, map[string]string{"error": "that is not a document"})
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if in.Base > d.Rev || in.Base < 0 {
		writeJSON(w, 400, map[string]string{"error": "that edit is from a revision this copy has not reached"})
		return
	}
	if in.Base < d.Rev {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "others edited first, catch up and send again", "behind": "1"})
		return
	}
	d.Body = string(op.Doc)
	d.Rev++
	d.Version++
	d.Dirty = !reflect.DeepEqual(parseBody(d.Body), d.saved)
	s.armAutosave(d)
	s.debugf("submit rev=%d changed=%v steps=%.300s", d.Rev, d.Dirty, string(in.Op))
	d.Edited = time.Now()
	kept, _ := json.Marshal(struct {
		Steps  []json.RawMessage `json:"steps"`
		Client string            `json:"client"`
	}{op.Steps, op.Client})
	d.log = append(d.log, Logged{Rev: d.Rev, By: "local", Op: kept})
	if len(d.log) > 2000 {
		d.log = d.log[len(d.log)-2000:]
	}
	writeJSON(w, 200, map[string]any{"rev": d.Rev, "version": d.Version, "op": json.RawMessage(kept), "missed": []Logged{}, "dirty": d.Dirty})
}

func (s *Server) collabPresence(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	d.mu.Lock()
	rev := d.Rev
	d.mu.Unlock()
	writeJSON(w, 200, map[string]any{"peers": []any{}, "me": "local", "rev": rev})
}

func (s *Server) lastEdit(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	d.mu.Lock()
	at := d.Edited
	d.mu.Unlock()
	writeJSON(w, 200, map[string]any{"by": "You", "at": at})
}

var unsafeName = func(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._ -", r)) {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func fileName(title, ext string) string {
	n := unsafeName(title)
	if n == "" {
		n = "document"
	}
	if len(n) > 80 {
		n = n[:80]
	}
	return n + "." + ext
}

// export answers the editor's download of a format: the document as it is on the screen.
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	format := r.PathValue("format")
	body := ""
	if r.Method == http.MethodPost {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
		if err != nil {
			writeJSON(w, 413, map[string]string{"error": "that document is too large to export"})
			return
		}
		body = string(raw)
	}
	if body == "" {
		d.mu.Lock()
		body = d.Body
		d.mu.Unlock()
	}
	out, mt, err := d.render(body, format, nil)
	if err != nil || mt == "" {
		writeJSON(w, 500, map[string]string{"error": "could not make that file"})
		return
	}
	w.Header().Set("Content-Type", mt)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fileName(d.Title, format)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(out)
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeJSON(w, 400, map[string]string{"error": "could not read the upload"})
		return
	}
	f, h, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "no file was sent"})
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16<<20+1))
	if err != nil || len(data) > 16<<20 {
		writeJSON(w, 413, map[string]string{"error": "that picture is too large"})
		return
	}
	ct := h.Header.Get("Content-Type")
	if ct == "" {
		ct = mime.TypeByExtension(path.Ext(h.Filename))
	}
	fid := newID()
	d.mu.Lock()
	d.files[fid] = File{Type: ct, Data: data}
	d.mu.Unlock()
	writeJSON(w, 200, map[string]string{"id": fid, "name": h.Filename, "src": "/documents/" + d.ID + "/files/" + fid + "?inline=1"})
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	d.mu.Lock()
	f, ok := d.files[r.PathValue("fid")]
	d.mu.Unlock()
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "no such file"})
		return
	}
	ct := strings.ToLower(f.Type)
	if !strings.HasPrefix(ct, "image/") || strings.Contains(ct, "svg") {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	_, _ = w.Write(f.Data)
}

// events is the live stream the page keeps open. Nothing else edits a file here, so it only holds the line open and beats.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, ": halyard\n\n")
	fl.Flush()
	t := time.NewTicker(25 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-t.C:
			fmt.Fprint(w, ": beat\n\n")
			fl.Flush()
		}
	}
}

// ---- the window's controls ----

func (s *Server) localSave(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	i, cancelled, err := s.SaveOrAsk(d.ID)
	switch {
	case err != nil:
		writeJSON(w, 400, map[string]string{"error": err.Error()})
	case cancelled:
		writeJSON(w, 200, map[string]any{"cancelled": true})
	default:
		writeJSON(w, 200, i)
	}
}

func (s *Server) localSaveAs(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	i, cancelled, err := s.SaveAsDialog(d.ID)
	switch {
	case err != nil:
		writeJSON(w, 400, map[string]string{"error": err.Error()})
	case cancelled:
		writeJSON(w, 200, map[string]any{"cancelled": true})
	default:
		writeJSON(w, 200, i)
	}
}

// SaveAsDialog asks where to keep the document with the computer's save window and writes it there. cancelled is true when the window was closed with no choice.
func (s *Server) SaveAsDialog(id string) (info Info, cancelled bool, err error) {
	d := s.doc(id)
	if d == nil {
		return Info{}, false, errors.New("that file is not open")
	}
	if s.Dialogs == nil {
		return Info{}, false, errors.New("this window has no save dialog")
	}
	d.mu.Lock()
	name := fileName(d.Title, defaultExt(d.Kind))
	kind := d.Kind
	if d.Path != "" {
		name = filepath.Base(d.Path)
	}
	d.mu.Unlock()
	p, err := s.Dialogs.Save("Save as", name, saveFilters(kind))
	if err != nil {
		return Info{}, false, err
	}
	if p == "" {
		return Info{}, true, nil
	}
	info, err = s.SaveAs(id, p)
	return info, false, err
}

// SaveOrAsk saves to the document's file, or asks where to keep it when it has none yet.
func (s *Server) SaveOrAsk(id string) (info Info, cancelled bool, err error) {
	info, err = s.Save(id)
	if IsNoPath(err) {
		return s.SaveAsDialog(id)
	}
	return info, false, err
}

// localExport asks where to put the file, then writes the document in that format there. The document's own file stays as it was.
func (s *Server) localExport(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	format := r.PathValue("format")
	if s.Dialogs == nil {
		writeJSON(w, 400, map[string]string{"error": "this window has no save dialog"})
		return
	}
	// what is on the screen is what is in the file: the editor sends its document, which is the newest edit
	raw, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
	p, err := s.Dialogs.Save("Export", fileName(d.Title, format), []Filter{{Name: strings.ToUpper(format) + " file", Pattern: "*." + format}})
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if p == "" {
		writeJSON(w, 200, map[string]any{"cancelled": true})
		return
	}
	if Ext(p) != format {
		p += "." + format
	}
	if _, err := s.exportBody(d.ID, p, string(raw)); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"path": p})
}

func (s *Server) localOpen(w http.ResponseWriter, r *http.Request) {
	if s.Dialogs == nil {
		writeJSON(w, 400, map[string]string{"error": "this window has no open dialog"})
		return
	}
	var in struct {
		Kind string `json:"kind"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in)
	if in.Kind == "" {
		in.Kind = KindDoc
	}
	p, err := s.Dialogs.Open("Open a file", Filters(in.Kind))
	if err != nil || p == "" {
		writeJSON(w, 200, map[string]any{"cancelled": err == nil})
		return
	}
	i, err := s.Open(p)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	u, _ := s.URL(i.ID)
	writeJSON(w, 200, map[string]any{"info": i, "url": u})
}

// List is every open document, oldest first.
func (s *Server) List() []Info {
	s.mu.Lock()
	ds := make([]*Doc, 0, len(s.docs))
	for _, d := range s.docs {
		ds = append(ds, d)
	}
	s.mu.Unlock()
	out := make([]Info, 0, len(ds))
	for _, d := range ds {
		out = append(out, d.Info())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

var _ = log.Printf

// rename is the title field of the editor. A document that is a file on disk is renamed on disk, in the folder it is in and with the
// same ending, because the name is the file's name here; a new document only takes the name.
func (s *Server) rename(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" || strings.ContainsAny(title, "/\\\x00") || title == "." || title == ".." {
		writeJSON(w, 400, map[string]string{"error": "that is not a name a file can have"})
		return
	}
	d.mu.Lock()
	old := d.Path
	d.mu.Unlock()
	if old != "" && title != strings.TrimSuffix(filepath.Base(old), filepath.Ext(old)) {
		np := filepath.Join(filepath.Dir(old), title+filepath.Ext(old))
		if _, err := os.Stat(np); err == nil {
			writeJSON(w, 409, map[string]string{"error": "a file with that name is already there"})
			return
		}
		if err := os.Rename(old, np); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		d.mu.Lock()
		d.Path = np
		d.mu.Unlock()
	}
	d.mu.Lock()
	d.Title = title
	d.mu.Unlock()
	back := "/write/"
	switch d.Kind {
	case KindSheet:
		back = "/sheets/"
	case KindDeck:
		back = "/slides/"
	}
	http.Redirect(w, r, back+d.ID+"?embed=1", http.StatusSeeOther)
}
