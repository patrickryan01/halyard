// Package office is Halyard's Documents, Sheets and Slides on files that live on this computer, with no network. The editors are
// Hearth's own (bundles vendored into static/, pinned to one Hearth release by tools/vendor-office.sh), and they talk to the same
// routes they talk to in Hearth. This package answers those routes for one person and one open file at a time: the file is the
// document, a save writes it back where it came from, and an export writes any other format. The converters are Hearth's, copied
// into docexport/.
package office

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/patrickryan01/halyard/internal/office/docexport"
)

// Kinds of file, the same names Hearth uses.
const (
	KindDoc   = "doc"
	KindSheet = "sheet"
	KindDeck  = "deck"
)

// File is a picture or other attachment of one open document.
type File struct {
	Type string
	Data []byte
}

// Logged is one committed edit, kept so an editor that is a step behind can catch up.
type Logged struct {
	Rev int64           `json:"rev"`
	By  string          `json:"by"`
	Op  json.RawMessage `json:"op"`
}

// Doc is one open file.
type Doc struct {
	mu       sync.Mutex
	ID       string
	Kind     string
	Path     string // where it is saved; empty until a new document is saved for the first time
	Title    string
	Body     string // the rich body: a ProseMirror document as JSON
	Rev      int64
	Version  int64
	Dirty    bool
	saved    any // the body as last read from or written to the file, to tell an edit from the editor tidying the document as it opens
	Edited   time.Time
	files    map[string]File
	log      []Logged
	autosave *time.Timer // set while an edit waits to be written to the file
	svc      *scriptSvc  // the scripts of this file, set when the window opens it
}

// Info is what the window shows about an open file.
type Info struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Path   string `json:"path"`
	Dirty  bool   `json:"dirty"`
	Format string `json:"format"`
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// Ext is a file name's extension, lower case, without the dot.
func Ext(name string) string { return strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) }

// Readable lists the Documents formats a file can be opened from.
var Readable = []string{"docx", "odt", "rtf", "html", "htm", "md", "markdown", "txt", "text", "epub", "pdf"}

// Writable lists the formats Documents saves and exports.
var Writable = []string{"docx", "odt", "rtf", "html", "md", "txt", "epub", "pdf"}

const maxFile = 64 << 20

// openDoc reads a file into a new Doc.
func openDoc(path string) (*Doc, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, errors.New("that is a folder")
	}
	if st.Size() > maxFile {
		return nil, errors.New("that file is too large to open")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ext := Ext(path)
	switch KindOf(ext) {
	case KindSheet:
		return openSheet(path, data, st.ModTime())
	case KindDeck:
		return openDeck(path, data, st.ModTime())
	}
	title := strings.TrimSpace(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	if title == "" {
		title = "Untitled document"
	}
	var res *docexport.Result
	switch ext {
	case "docx":
		res, err = docexport.FromDOCX(data)
	case "odt":
		res, err = docexport.FromODT(data)
	case "rtf":
		res, err = docexport.FromRTF(data)
	case "html", "htm":
		res, err = docexport.FromHTML(data)
	case "pdf":
		res, err = docexport.FromPDF(data)
	case "epub":
		res, err = docexport.FromEPUB(data)
	case "md", "markdown":
		res = docexport.FromMarkdown([]byte(strings.ToValidUTF8(string(data), "\uFFFD")))
	case "txt", "text":
		res = docexport.FromText([]byte(strings.ToValidUTF8(string(data), "\uFFFD")))
	default:
		return nil, fmt.Errorf("Halyard opens .docx, .odt, .rtf, .epub, .pdf, .html, .md and .txt documents, .xlsx, .xls, .ods, .csv and .tsv sheets, and .pptx and .odp presentations, not .%s", ext)
	}
	if err != nil {
		return nil, fmt.Errorf("that file could not be read as a %s document", ext)
	}
	if res.Title != "" && (ext == "odt" || ext == "html" || ext == "htm" || ext == "epub") {
		title = res.Title
	}
	d := &Doc{ID: newID(), Kind: KindDoc, Path: path, Title: title, Rev: 0, Version: 1, files: map[string]File{}, Edited: st.ModTime()}
	srcs := map[string]string{}
	for i, im := range res.Images {
		fid := newID()
		d.files[fid] = File{Type: im.Type, Data: im.Data}
		srcs[fmt.Sprintf("import:%d", i)] = "/documents/" + d.ID + "/files/" + fid + "?inline=1"
	}
	d.Body = rewriteSrcs(res.Doc, srcs)
	d.saved = parseBody(d.Body)
	return d, nil
}

// newDoc is a blank document.
func newDoc(title string) *Doc {
	if title == "" {
		title = "Untitled document"
	}
	empty := `{"type":"doc","content":[{"type":"paragraph"}]}`
	return &Doc{ID: newID(), Kind: KindDoc, Title: title, Body: empty, Version: 1, files: map[string]File{}, Edited: time.Now(), saved: parseBody(empty)}
}

// rewriteSrcs swaps the import:N placeholders for the stored pictures' addresses, and drops a picture that could not be stored.
func rewriteSrcs(doc *docexport.Node, srcs map[string]string) string {
	var walk func(n *docexport.Node)
	walk = func(n *docexport.Node) {
		kept := n.Content[:0]
		for _, c := range n.Content {
			if c.Type == "image" {
				src, _ := c.Attrs["src"].(string)
				to, ok := srcs[src]
				if !ok {
					continue
				}
				c.Attrs["src"] = to
			}
			walk(c)
			kept = append(kept, c)
		}
		n.Content = kept
	}
	walk(doc)
	b, _ := json.Marshal(doc)
	return string(b)
}

// Info describes the file.
func (d *Doc) Info() Info {
	d.mu.Lock()
	defer d.mu.Unlock()
	return Info{ID: d.ID, Kind: d.Kind, Title: d.Title, Path: d.Path, Dirty: d.Dirty, Format: Ext(d.Path)}
}

// image hands the converters the pictures of this document.
type images struct {
	d   *Doc
	max int
}

func (m *images) Fetch(src string) ([]byte, string, bool) {
	if m.max <= 0 {
		return nil, "", false
	}
	i := strings.Index(src, "/files/")
	if i < 0 {
		return nil, "", false
	}
	fid := src[i+len("/files/"):]
	if j := strings.IndexAny(fid, "?#"); j >= 0 {
		fid = fid[:j]
	}
	f, ok := m.d.files[fid]
	if !ok {
		return nil, "", false
	}
	m.max--
	return f.Data, f.Type, true
}

// render writes a document body in a format, and says the file's MIME type. cur is the file the document was opened from when this save goes back onto it:
// what the edit did not touch (styles, theme, layouts, headers, fonts, pictures, slides nobody changed) is carried over from it byte for byte.
func (d *Doc) render(body, format string, cur []byte) ([]byte, string, error) {
	switch d.Kind {
	case KindSheet:
		out, err := d.renderSheet(body, format, cur)
		return out, mimeOf[format], err
	case KindDeck:
		out, err := d.renderDeck(body, format, cur)
		return out, mimeOf[format], err
	}
	doc, err := docexport.Parse(body)
	if err != nil {
		return nil, "", errors.New("this document could not be read")
	}
	imgs := &images{d: d, max: 200}
	var out []byte
	switch format {
	case "docx":
		out, err = docexport.DOCXOnto(doc, d.Title, imgs, cur)
	case "odt":
		out, err = docexport.ODT(doc, d.Title, imgs)
	case "rtf":
		out = docexport.RTF(doc, imgs)
	case "epub":
		out, err = docexport.EPUB(doc, d.Title, d.ID, imgs)
	case "html", "htm":
		out = docexport.HTML(doc, d.Title, imgs)
	case "md", "markdown":
		out = []byte(docexport.Markdown(doc))
	case "txt", "text":
		out = []byte(docexport.Text(doc))
	case "pdf":
		out, err = docexport.PDF(doc, d.Title, imgs)
	default:
		return nil, "", fmt.Errorf("Documents saves .docx, .odt, .rtf, .epub, .html, .md, .txt and .pdf files, not .%s", format)
	}
	return out, mimeOf[format], err
}

var mimeOf = map[string]string{
	"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"odt":  "application/vnd.oasis.opendocument.text",
	"rtf":  "application/rtf",
	"epub": "application/epub+zip",
	"html": "text/html; charset=utf-8",
	"htm":  "text/html; charset=utf-8",
	"md":   "text/markdown; charset=utf-8",
	"txt":  "text/plain; charset=utf-8",
	"pdf":  "application/pdf",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"ods":  "application/vnd.oasis.opendocument.spreadsheet",
	"csv":  "text/csv; charset=utf-8",
	"tsv":  "text/tab-separated-values; charset=utf-8",
	"pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	"odp":  "application/vnd.oasis.opendocument.presentation",
}

// writeFile puts bytes at a path the way a save should: a new file next to the old one first, then moved over it, so a save that
// is cut short never leaves half a document where a whole one was.
func writeFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".halyard-save-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	// a file that was there keeps its permissions; a new one gets the ordinary ones, which a temp file does not have
	if st, err := os.Stat(path); err == nil {
		_ = os.Chmod(name, st.Mode().Perm())
	} else {
		_ = os.Chmod(name, 0o644)
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// parseBody reads a body as plain values, so two bodies that say the same thing compare equal whatever order their keys came in.
func parseBody(b string) any {
	var v any
	if json.Unmarshal([]byte(b), &v) != nil {
		return nil
	}
	return v
}
