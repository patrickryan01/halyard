package office

// Sheets and Slides on files that live on this computer. The editors are Hearth's own (static/sheets.js, sheetsui.js, deck.js,
// slidesui.js) and the formula engine in the page is the Go one compiled for the browser (static/sheets.wasm). The file converters are
// Hearth's too, copied into sheets/ and slides/. A sheet's body is the grid as JSON and a presentation's body is the deck as JSON,
// the same bodies Hearth keeps; the file is the document, and an edit is applied to the body with the same Kind Hearth uses.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/office/sheets"
	"github.com/patrickryan01/halyard/internal/office/slides"
)

// File endings each kind opens and saves.
var (
	ReadableSheets = []string{"xlsx", "xlsm", "xls", "ods", "csv", "tsv"}
	WritableSheets = []string{"xlsx", "ods", "csv", "tsv", "html", "pdf"}
	ReadableDecks  = []string{"pptx", "odp"}
	WritableDecks  = []string{"pptx", "odp", "pdf"}
)

// KindOf says which editor a file with this ending opens in, or "" when none does.
func KindOf(ext string) string {
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	for _, e := range ReadableSheets {
		if e == ext {
			return KindSheet
		}
	}
	for _, e := range ReadableDecks {
		if e == ext {
			return KindDeck
		}
	}
	for _, e := range Readable {
		if e == ext {
			return KindDoc
		}
	}
	return ""
}

// Pattern is the open window's list of endings for a kind.
func pattern(exts []string) string {
	p := make([]string, len(exts))
	for i, e := range exts {
		p[i] = "*." + e
	}
	return strings.Join(p, ";")
}

// openSheet reads a spreadsheet file into a new Doc.
func openSheet(path string, data []byte, mod time.Time) (*Doc, error) {
	ext := Ext(path)
	var g *sheets.Grid
	var err error
	switch ext {
	case "xlsx", "xlsm":
		g, err = sheets.FromXLSX(bytes.NewReader(data))
	case "xls":
		g, err = sheets.FromXLS(bytes.NewReader(data))
	case "ods":
		g, err = sheets.FromODS(bytes.NewReader(data))
	default:
		g, err = sheets.FromCSV(data)
	}
	if err != nil {
		if errors.Is(err, sheets.ErrTooBig) {
			return nil, err
		}
		return nil, fmt.Errorf("that file could not be read as a .%s spreadsheet", ext)
	}
	d := &Doc{ID: newID(), Kind: KindSheet, Path: path, Title: titleOf(path, "Untitled sheet"), Version: 1, files: map[string]File{}, Edited: mod}
	d.Body = g.String()
	d.saved = parseBody(d.Body)
	return d, nil
}

// openDeck reads a presentation file into a new Doc.
func openDeck(path string, data []byte, mod time.Time) (*Doc, error) {
	ext := Ext(path)
	var dk *slides.Deck
	var err error
	if ext == "odp" {
		dk, _, err = slides.FromODP(data)
	} else {
		dk, _, err = slides.FromPPTX(data)
	}
	if err != nil {
		return nil, fmt.Errorf("that file could not be read as a .%s presentation", ext)
	}
	d := &Doc{ID: newID(), Kind: KindDeck, Path: path, Title: titleOf(path, "Untitled presentation"), Version: 1, files: map[string]File{}, Edited: mod}
	d.Body = dk.String()
	d.saved = parseBody(d.Body)
	return d, nil
}

func titleOf(path, fallback string) string {
	t := strings.TrimSpace(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	if t == "" {
		return fallback
	}
	return t
}

// newSheet is a blank spreadsheet and newDeck a blank presentation.
func newSheet(title string) *Doc {
	if title == "" {
		title = "Untitled sheet"
	}
	body := sheets.New().String()
	return &Doc{ID: newID(), Kind: KindSheet, Title: title, Body: body, Version: 1, files: map[string]File{}, Edited: time.Now(), saved: parseBody(body)}
}

func newDeck(title string) *Doc {
	if title == "" {
		title = "Untitled presentation"
	}
	body := slides.New(title).String()
	return &Doc{ID: newID(), Kind: KindDeck, Title: title, Body: body, Version: 1, files: map[string]File{}, Edited: time.Now(), saved: parseBody(body)}
}

// renderSheet writes a sheet body as a file. A formula that reads the web (IMPORTDATA and the like) shows what the web says now when it can be reached.
func (d *Doc) renderSheet(body, format string, cur []byte) ([]byte, error) {
	g, err := sheets.Parse(body)
	if err != nil {
		return nil, errors.New("this sheet could not be read")
	}
	res := localResolver
	if d.svc != nil {
		res = d.svc.resolverFor(d, g)
	}
	if sheets.UsesFeeds(g) || len(res.Customs) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sheets.ResolveFeeds(ctx, g, res)
	}
	switch format {
	case "xlsx":
		return g.XLSXOnto(cur)
	case "ods":
		return g.ODS()
	case "csv":
		return g.CSV()
	case "tsv":
		return g.TSV()
	case "html", "htm":
		return g.HTML(d.Title)
	case "pdf":
		return g.PDF(d.Title)
	}
	return nil, fmt.Errorf("Sheets saves .xlsx, .ods, .csv, .tsv, .html and .pdf files, not .%s", format)
}

// renderDeck writes a presentation body as a file.
func (d *Doc) renderDeck(body, format string, cur []byte) ([]byte, error) {
	dk, err := slides.Parse(body)
	if err != nil {
		return nil, errors.New("this presentation could not be read")
	}
	switch format {
	case "pptx":
		return dk.PPTXOnto(cur)
	case "odp":
		return dk.ODP()
	case "pdf":
		return dk.PDF(d.Title)
	}
	return nil, fmt.Errorf("Slides saves .pptx, .odp and .pdf files, not .%s", format)
}

// applyOp is an edit of a sheet or a presentation: the Kind Hearth commits edits with, so an edit means the same thing here.
func applyOp(kind, body string, op json.RawMessage) (string, error) {
	if kind == KindSheet {
		return sheets.Kind{}.ApplyAs(body, op, "local")
	}
	return slides.Kind{}.Apply(body, op)
}

func transformOp(kind string, op, done json.RawMessage) (json.RawMessage, error) {
	if kind == KindSheet {
		return sheets.Kind{}.Transform(op, done)
	}
	return slides.Kind{}.Transform(op, done)
}

// web is how a formula or a picture reaches an address on the internet. It only runs when the sheet asks, and only for web pages.
var web = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	return nil
}}

func fetchWeb(ctx context.Context, raw string, max int64, typePrefix string) ([]byte, string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, "", errors.New("that is not a web address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Halyard")
	resp, err := web.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("the site answered %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if typePrefix != "" && !strings.HasPrefix(strings.ToLower(ct), typePrefix) {
		return nil, "", errors.New("that address is not a " + strings.TrimSuffix(typePrefix, "/"))
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(b)) > max {
		return nil, "", errors.New("that is too large")
	}
	return b, ct, nil
}

// localResolver answers the formulas that look outside the sheet. A web address is fetched; another Hearth sheet and the assistant are
// Hearth's own, so a file on this computer has no source for them.
var localResolver = &sheets.Resolver{
	Fetch: func(ctx context.Context, u string) ([]byte, error) {
		b, _, err := fetchWeb(ctx, u, 5<<20, "")
		return b, err
	},
	Range: func(ctx context.Context, ref, rng string) ([][]any, error) { return nil, sheets.ErrNoSource },
	Ask:   func(ctx context.Context, prompt string) (string, error) { return "", sheets.ErrNoSource },
}

var feedFns = map[string]bool{"IMPORTRANGE": true, "IMPORTDATA": true, "IMPORTHTML": true, "IMPORTXML": true, "IMPORTFEED": true, "AI": true}

// sheetImports answers a page's list of outside requests, the way Hearth's route does.
func (s *Server) sheetImports(w http.ResponseWriter, r *http.Request) {
	if s.pathDoc(w, r) == nil {
		return
	}
	var in struct {
		Reqs []sheets.Request `json:"reqs"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil || len(in.Reqs) == 0 || len(in.Reqs) > 40 {
		writeJSON(w, 400, map[string]string{"error": "malformed request"})
		return
	}
	d := s.pathDoc(w, r)
	res := localResolver
	if d.svc != nil {
		res = &sheets.Resolver{}
		*res = *localResolver
		res.Custom = func(ctx context.Context, name string, args []string) ([][]any, error) {
			return d.svc.runCustom(ctx, d, name, args)
		}
	}
	out := make([]sheets.Answer, len(in.Reqs))
	done := make(chan int, len(in.Reqs))
	slots := make(chan struct{}, 6) // a script runtime each: a burst of custom functions is worked through, not all at once
	for i, q := range in.Reqs {
		custom := strings.HasPrefix(q.Fn, sheets.CustomPrefix) && len(q.Fn) > len(sheets.CustomPrefix)
		if !custom && (!feedFns[q.Fn] || len(q.Args) == 0 || len(q.Args) > 4) || custom && len(q.Args) > 20 {
			out[i] = sheets.Answer{Key: q.Key, Err: sheets.ErrValue}
			done <- i
			continue
		}
		q.Key = sheets.FeedKey(q.Fn, q.Args)
		go func(i int, q sheets.Request) {
			slots <- struct{}{}
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
			defer cancel()
			out[i] = res.Answer(ctx, q)
			done <- i
		}(i, q)
	}
	for range in.Reqs {
		<-done
	}
	writeJSON(w, 200, map[string]any{"answers": out})
}

// sheetImage serves a picture a sheet's IMAGE function names, fetched here so the page never loads from another site.
func (s *Server) sheetImage(w http.ResponseWriter, r *http.Request) {
	if s.pathDoc(w, r) == nil {
		return
	}
	b, ct, err := fetchWeb(r.Context(), r.URL.Query().Get("u"), 8<<20, "image/")
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": "that picture could not be fetched"})
		return
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(b)
}

// editorPage draws the page of an open sheet or presentation.
func (s *Server) editorPage(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	d.mu.Lock()
	data := map[string]any{"ID": d.ID, "Title": d.Title, "Path": d.Path}
	kind := d.Kind
	d.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if kind == KindSheet {
		_ = sheetTmpl.Execute(w, data)
	} else {
		_ = deckTmpl.Execute(w, data)
	}
}

// exportGet is a download link of the page (Download as, Print) answered for a computer: it asks where to put the file with the computer's
// own save window, writes it there, and answers "no content", so the page stays where it is.
func (s *Server) exportGet(w http.ResponseWriter, r *http.Request) {
	d := s.pathDoc(w, r)
	if d == nil {
		return
	}
	format := strings.ToLower(r.PathValue("ext"))
	if s.Dialogs == nil {
		writeJSON(w, 400, map[string]string{"error": "this window has no save dialog"})
		return
	}
	d.mu.Lock()
	name := fileName(d.Title, format)
	kind := d.Kind
	d.mu.Unlock()
	p, err := s.Dialogs.Save("Export", name, []Filter{{Name: strings.ToUpper(format) + " file", Pattern: "*." + format}})
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if p == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if Ext(p) != format {
		p += "." + format
	}
	if _, err := s.ExportTo(d.ID, p); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	s.debugf("exported %s %s", kind, p)
	w.WriteHeader(http.StatusNoContent)
}

func emptyJSON(v any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, v) }
}

func notOffline(msg string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 404, map[string]string{"error": msg}) }
}

// submitOther commits an edit of a sheet or a presentation. One person edits the file, so an edit is nearly always written against the
// newest revision; one that is a step behind is rebased over the edits since, the way Hearth's server does.
func (s *Server) submitOther(w http.ResponseWriter, r *http.Request, d *Doc) {
	var in struct {
		Base int64           `json:"base"`
		Op   json.RawMessage `json:"op"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&in); err != nil || len(in.Op) == 0 {
		writeJSON(w, 400, map[string]string{"error": "malformed edit"})
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if in.Base > d.Rev || in.Base < 0 {
		writeJSON(w, 400, map[string]string{"error": "that edit is from a revision this copy has not reached"})
		return
	}
	op := in.Op
	missed := []Logged{}
	if in.Base < d.Rev {
		for _, l := range d.log {
			if l.Rev > in.Base {
				missed = append(missed, l)
			}
		}
		if len(missed) == 0 || missed[0].Rev != in.Base+1 {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "this copy is too far behind, reload the document", "reload": "1"})
			return
		}
		for _, m := range missed {
			var err error
			if op, err = transformOp(d.Kind, op, m.Op); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
		}
	}
	nb, err := applyOp(d.Kind, d.Body, op)
	if err != nil {
		code := 400
		if errors.Is(err, sheets.ErrProtected) {
			code = 403
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	d.Body = nb
	d.Rev++
	d.Version++
	d.Dirty = !reflect.DeepEqual(parseBody(d.Body), d.saved)
	s.armAutosave(d)
	d.Edited = time.Now()
	d.log = append(d.log, Logged{Rev: d.Rev, By: "local", Op: op})
	if len(d.log) > 2000 {
		d.log = d.log[len(d.log)-2000:]
	}
	s.debugf("submit %s rev=%d changed=%v", d.Kind, d.Rev, d.Dirty)
	writeJSON(w, 200, map[string]any{"rev": d.Rev, "version": d.Version, "op": op, "missed": missed, "dirty": d.Dirty})
}
