package office

// Documents, Sheets and Slides without a window: list, read, make, change and export the files, for the MCP server and so for the assistant
// panel and every connected app. A file is changed the way the editors change it (the same Kinds Hearth commits edits with, the same
// converters, and a save that carries over what the edit did not touch), and written with the save that never leaves half a file.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/office/docexport"
	"github.com/patrickryan01/halyard/internal/office/sheets"
	"github.com/patrickryan01/halyard/internal/office/slides"
)

// listed are the endings a listing offers: the formats people keep their work in.
var listed = map[string]bool{"docx": true, "odt": true, "rtf": true, "md": true, "txt": true, "pdf": true, "epub": true,
	"xlsx": true, "xls": true, "ods": true, "csv": true, "tsv": true, "pptx": true, "odp": true}

// FileInfo is one file in a listing.
type FileInfo struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"` // doc, sheet or deck
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

// ListFiles lists the documents, sheets and presentations in a folder, newest first.
func ListFiles(dir string, recursive bool, limit int) ([]FileInfo, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	st, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, errors.New("that is not a folder")
	}
	out := []FileInfo{}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && (!recursive || strings.HasPrefix(d.Name(), ".") || strings.Count(strings.TrimPrefix(p, dir), string(filepath.Separator)) > 6) {
				return filepath.SkipDir
			}
			return nil
		}
		ext := Ext(p)
		if !listed[ext] || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "~$") {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return nil
		}
		out = append(out, FileInfo{Path: p, Kind: KindOf(ext), Size: info.Size(), Modified: info.ModTime().Format(time.RFC3339)})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Modified > out[j].Modified })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, err
}

// TabView is one tab of a sheet as the person sees it: every value worked out, and the formulas that made them.
type TabView struct {
	Name     string            `json:"name"`
	Rows     int               `json:"rows"`
	Cols     int               `json:"cols"`
	CSV      string            `json:"csv"`
	Formulas map[string]string `json:"formulas,omitempty"`
}

// SlideView is one slide's text.
type SlideView struct {
	Number int      `json:"number"`
	Texts  []string `json:"texts"`
	Notes  string   `json:"notes,omitempty"`
}

// View is what reading a file returns.
type View struct {
	Path      string      `json:"path"`
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	Markdown  string      `json:"markdown,omitempty"`
	Tabs      []TabView   `json:"tabs,omitempty"`
	Slides    []SlideView `json:"slides,omitempty"`
	Truncated bool        `json:"truncated,omitempty"`
}

const maxView = 60000

// ReadFile reads a file for a reader that is not a window: a document as Markdown, a sheet as its tabs, a presentation as its slides.
func ReadFile(path string) (*View, error) {
	d, err := openDoc(path)
	if err != nil {
		return nil, err
	}
	v := &View{Path: path, Kind: d.Kind, Title: d.Title}
	switch d.Kind {
	case KindSheet:
		g, err := sheets.Parse(d.Body)
		if err != nil {
			return nil, err
		}
		for _, t := range g.All() {
			tv := TabView{Name: t.TabName(), Rows: t.Rows, Cols: t.Cols, Formulas: map[string]string{}}
			b, _ := t.CSV()
			tv.CSV = string(b)
			if len(tv.CSV) > maxView {
				tv.CSV, v.Truncated = tv.CSV[:maxView], true
			}
			for k, c := range t.Cells {
				if strings.HasPrefix(c.V, "=") && len(tv.Formulas) < 200 {
					tv.Formulas[k] = c.V
				}
			}
			v.Tabs = append(v.Tabs, tv)
		}
	case KindDeck:
		dk, err := slides.Parse(d.Body)
		if err != nil {
			return nil, err
		}
		for i, s := range dk.Slides {
			sv := SlideView{Number: i + 1, Notes: s.Notes}
			for _, e := range s.Els {
				if t := strings.TrimSpace(e.Text); t != "" {
					sv.Texts = append(sv.Texts, t)
				}
			}
			v.Slides = append(v.Slides, sv)
		}
	default:
		n, err := docexport.Parse(d.Body)
		if err != nil {
			return nil, err
		}
		v.Markdown = docexport.Markdown(n)
		if len(v.Markdown) > maxView {
			v.Markdown, v.Truncated = v.Markdown[:maxView], true
		}
	}
	return v, nil
}

// SlideSpec is a slide to add: a title, bullets and speaker notes.
type SlideSpec struct {
	Title   string   `json:"title"`
	Bullets []string `json:"bullets,omitempty"`
	Notes   string   `json:"notes,omitempty"`
}

// NewSpec is what a new file starts with. The kind comes from the ending of the path.
type NewSpec struct {
	Path     string      `json:"path"`
	Title    string      `json:"title,omitempty"`
	Markdown string      `json:"markdown,omitempty"`
	Rows     [][]string  `json:"rows,omitempty"`
	Slides   []SlideSpec `json:"slides,omitempty"`
}

// CreateFile makes a new file. It never replaces one that is there.
func CreateFile(path string, spec NewSpec) error {
	if _, err := os.Stat(path); err == nil {
		return errors.New("a file is already there; edit it, or choose another name")
	}
	ext := Ext(path)
	title := spec.Title
	if title == "" {
		title = titleOf(path, "Untitled")
	}
	var d *Doc
	switch KindOf(ext) {
	case KindSheet:
		d = newSheet(title)
		if len(spec.Rows) > 0 {
			body, err := setRows(d.Body, "", 0, spec.Rows)
			if err != nil {
				return err
			}
			d.Body = body
		}
	case KindDeck:
		d = newDeck(title)
		dk, _ := slides.Parse(d.Body)
		if len(spec.Slides) > 0 {
			dk.Slides = nil
			for i, s := range spec.Slides {
				dk.Slides = append(dk.Slides, makeSlide(i+1, s, i == 0))
			}
		}
		d.Body = dk.String()
	case KindDoc:
		d = newDoc(title)
		if strings.TrimSpace(spec.Markdown) != "" {
			res := docexport.FromMarkdown([]byte(spec.Markdown))
			b, _ := json.Marshal(res.Doc)
			d.Body = string(b)
		}
	default:
		return fmt.Errorf("Halyard makes .docx, .odt, .rtf, .md, .txt, .xlsx, .ods, .csv, .pptx and .odp files, not .%s", ext)
	}
	out, _, err := d.render(d.Body, ext, nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFile(path, out)
}

func makeSlide(n int, s SlideSpec, first bool) slides.Slide {
	id := "s" + strconv.Itoa(n) + newID()[:6]
	sl := slides.Slide{ID: id, Notes: s.Notes}
	if first && len(s.Bullets) == 0 {
		sl.Els = []slides.El{{ID: id + "t", T: "text", X: 100, Y: 250, W: 1080, H: 130, Text: s.Title, Size: 64, B: true, Al: "c"}}
		return sl
	}
	sl.Els = append(sl.Els, slides.El{ID: id + "t", T: "text", X: 80, Y: 50, W: 1120, H: 110, Text: s.Title, Size: 44, B: true})
	if len(s.Bullets) > 0 {
		sl.Els = append(sl.Els, slides.El{ID: id + "b", T: "text", X: 80, Y: 190, W: 1120, H: 470, Text: strings.Join(s.Bullets, "\n"), Size: 28, List: "ul"})
	}
	return sl
}

// setRows writes rows of text into a tab from a row and a column of zero.
func setRows(body, tabID string, firstRow int, rows [][]string) (string, error) {
	var cells []sheets.SetCell
	for r, row := range rows {
		for c, v := range row {
			if v == "" {
				continue
			}
			v := v
			cells = append(cells, sheets.SetCell{C: sheets.Addr(firstRow+r, c), V: &v})
		}
	}
	if len(cells) == 0 {
		return body, nil
	}
	for len(cells) > 0 {
		n := min(len(cells), 2000)
		raw, _ := json.Marshal(sheets.Op{T: "set", Cells: cells[:n], Tab: tabID})
		var err error
		if body, err = applyOp(KindSheet, body, raw); err != nil {
			return "", err
		}
		cells = cells[n:]
	}
	return body, nil
}

// Replace is one find and replace in a document or in the text of a presentation.
type Replace struct {
	Find string `json:"find"`
	With string `json:"with"`
	All  bool   `json:"all,omitempty"`
}

// CellSet puts a value, or a formula that starts with =, in one cell.
type CellSet struct {
	Tab   string `json:"tab,omitempty"`
	Cell  string `json:"cell"`
	Value string `json:"value"`
}

// SlideText replaces text on one slide (counted from 1), or on all of them when Slide is 0.
type SlideText struct {
	Slide int    `json:"slide,omitempty"`
	Find  string `json:"find"`
	With  string `json:"with"`
}

// SlideNotes sets one slide's speaker notes.
type SlideNotes struct {
	Slide int    `json:"slide"`
	Notes string `json:"notes"`
}

// EditSpec is a change to a file. Each kind uses the fields that fit it.
type EditSpec struct {
	Path string `json:"path"`
	// documents
	Replace        []Replace `json:"replace,omitempty"`
	AppendMarkdown string    `json:"appendMarkdown,omitempty"`
	// sheets
	SetCells   []CellSet  `json:"setCells,omitempty"`
	AppendRows [][]string `json:"appendRows,omitempty"`
	RowsTab    string     `json:"rowsTab,omitempty"`
	AddTab     string     `json:"addTab,omitempty"`
	// presentations
	AddSlides    []SlideSpec  `json:"addSlides,omitempty"`
	AddSlidesAt  int          `json:"addSlidesAt,omitempty"`
	SetSlideText []SlideText  `json:"setSlideText,omitempty"`
	SetNotes     []SlideNotes `json:"setNotes,omitempty"`
	DeleteSlides []int        `json:"deleteSlides,omitempty"`
}

// EditFile changes a file and says what it did.
func EditFile(path string, e EditSpec) (string, error) {
	cur, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	d, err := openDoc(path)
	if err != nil {
		return "", err
	}
	var did []string
	switch d.Kind {
	case KindSheet:
		g, err := sheets.Parse(d.Body)
		if err != nil {
			return "", err
		}
		tabID := func(name string) (string, error) {
			if name == "" {
				return "", nil
			}
			t := g.ByName(name)
			if t == nil {
				return "", fmt.Errorf("there is no tab called %q", name)
			}
			return t.ID, nil
		}
		body := d.Body
		if e.AddTab != "" {
			raw, _ := json.Marshal(sheets.Op{T: "addtab", ID: "t" + newID()[:8], Name: e.AddTab})
			if body, err = applyOp(KindSheet, body, raw); err != nil {
				return "", err
			}
			did = append(did, "added the tab "+e.AddTab)
		}
		for _, c := range e.SetCells {
			id, err := tabID(c.Tab)
			if err != nil {
				return "", err
			}
			if _, _, ok := sheets.ParseAddr(strings.ToUpper(c.Cell)); !ok {
				return "", fmt.Errorf("%q is not a cell address", c.Cell)
			}
			v := c.Value
			raw, _ := json.Marshal(sheets.Op{T: "set", Tab: id, Cells: []sheets.SetCell{{C: strings.ToUpper(c.Cell), V: &v}}})
			if body, err = applyOp(KindSheet, body, raw); err != nil {
				return "", err
			}
		}
		if len(e.SetCells) > 0 {
			did = append(did, fmt.Sprintf("set %d cells", len(e.SetCells)))
		}
		if len(e.AppendRows) > 0 {
			id, err := tabID(e.RowsTab)
			if err != nil {
				return "", err
			}
			g2, _ := sheets.Parse(body)
			t := g2.Tab(id)
			last := -1
			for k := range t.Cells {
				if r, _, ok := sheets.ParseAddr(k); ok && r > last {
					last = r
				}
			}
			if body, err = setRows(body, id, last+1, e.AppendRows); err != nil {
				return "", err
			}
			did = append(did, fmt.Sprintf("added %d rows", len(e.AppendRows)))
		}
		d.Body = body
	case KindDeck:
		dk, err := slides.Parse(d.Body)
		if err != nil {
			return "", err
		}
		for _, r := range e.SetSlideText {
			n := 0
			for i := range dk.Slides {
				if r.Slide != 0 && r.Slide != i+1 {
					continue
				}
				for j := range dk.Slides[i].Els {
					if strings.Contains(dk.Slides[i].Els[j].Text, r.Find) {
						dk.Slides[i].Els[j].Text = strings.ReplaceAll(dk.Slides[i].Els[j].Text, r.Find, r.With)
						n++
					}
				}
			}
			if n == 0 {
				return "", fmt.Errorf("%q is not on the slide text", r.Find)
			}
			did = append(did, fmt.Sprintf("replaced text in %d places", n))
		}
		for _, n := range e.SetNotes {
			if n.Slide < 1 || n.Slide > len(dk.Slides) {
				return "", fmt.Errorf("there is no slide %d", n.Slide)
			}
			dk.Slides[n.Slide-1].Notes = n.Notes
			did = append(did, fmt.Sprintf("set the notes of slide %d", n.Slide))
		}
		if len(e.AddSlides) > 0 {
			at := e.AddSlidesAt
			if at <= 0 || at > len(dk.Slides) {
				at = len(dk.Slides)
			} else {
				at--
			}
			var add []slides.Slide
			for i, s := range e.AddSlides {
				add = append(add, makeSlide(len(dk.Slides)+i+1, s, false))
			}
			dk.Slides = append(dk.Slides[:at], append(add, dk.Slides[at:]...)...)
			did = append(did, fmt.Sprintf("added %d slides", len(add)))
		}
		del := append([]int{}, e.DeleteSlides...)
		sort.Sort(sort.Reverse(sort.IntSlice(del)))
		for _, n := range del {
			if n < 1 || n > len(dk.Slides) {
				return "", fmt.Errorf("there is no slide %d", n)
			}
			dk.Slides = append(dk.Slides[:n-1], dk.Slides[n:]...)
			did = append(did, fmt.Sprintf("deleted slide %d", n))
		}
		if len(dk.Slides) == 0 {
			return "", errors.New("a presentation keeps at least one slide")
		}
		d.Body = dk.String()
	default:
		var root map[string]any
		if err := json.Unmarshal([]byte(d.Body), &root); err != nil {
			return "", err
		}
		for _, r := range e.Replace {
			if r.Find == "" {
				return "", errors.New("find cannot be empty")
			}
			n := replaceText(root, r)
			if n == 0 {
				return "", fmt.Errorf("%q is not in the document", r.Find)
			}
			did = append(did, fmt.Sprintf("replaced %q in %d places", r.Find, n))
		}
		if strings.TrimSpace(e.AppendMarkdown) != "" {
			res := docexport.FromMarkdown([]byte(e.AppendMarkdown))
			b, _ := json.Marshal(res.Doc)
			var add map[string]any
			_ = json.Unmarshal(b, &add)
			content, _ := root["content"].([]any)
			if more, ok := add["content"].([]any); ok {
				root["content"] = append(content, more...)
			}
			did = append(did, "added text at the end")
		}
		b, _ := json.Marshal(root)
		d.Body = string(b)
	}
	if len(did) == 0 {
		return "", errors.New("nothing to change: say what to replace, set or add")
	}
	out, _, err := d.render(d.Body, Ext(path), cur)
	if err != nil {
		return "", err
	}
	if err := writeFile(path, out); err != nil {
		return "", err
	}
	return strings.Join(did, "; "), nil
}

// replaceText changes text nodes in place and counts the changes. A find that spans two styled runs is not seen.
func replaceText(n any, r Replace) int {
	count := 0
	switch v := n.(type) {
	case map[string]any:
		if t, ok := v["text"].(string); ok && strings.Contains(t, r.Find) {
			if r.All {
				count += strings.Count(t, r.Find)
				v["text"] = strings.ReplaceAll(t, r.Find, r.With)
			} else {
				count++
				v["text"] = strings.Replace(t, r.Find, r.With, 1)
			}
			if !r.All {
				return count
			}
		}
		if c, ok := v["content"]; ok {
			count += replaceText(c, r)
		}
	case []any:
		for _, x := range v {
			count += replaceText(x, r)
			if count > 0 && !r.All {
				return count
			}
		}
	}
	return count
}

// ExportFile writes a file in another format, next to it unless to says where, and returns the new path. The original is not touched.
func ExportFile(path, format, to string) (string, error) {
	format = strings.ToLower(strings.TrimPrefix(format, "."))
	d, err := openDoc(path)
	if err != nil {
		return "", err
	}
	if to == "" {
		to = strings.TrimSuffix(path, filepath.Ext(path)) + "." + format
	}
	if filepath.Clean(to) == filepath.Clean(path) {
		return "", errors.New("choose a different name or format; export never replaces the original")
	}
	out, _, err := d.render(d.Body, format, nil)
	if err != nil {
		return "", err
	}
	if err := writeFile(to, out); err != nil {
		return "", err
	}
	return to, nil
}
