package office

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/patrickryan01/halyard/internal/office/scripting"
	"github.com/patrickryan01/halyard/internal/office/sheets"
)

func init() {
	scripting.RegisterHost(scripting.ScopeDocRead, "doc.info", "sheet.info", "sheet.read", "doc.text")
	scripting.RegisterHost(scripting.ScopeFetch, "net.get")
	scripting.RegisterHost(scripting.ScopeDocWrite, "sheet.setValues", "sheet.format", "sheet.clear", "sheet.note", "sheet.insert", "sheet.delete", "sheet.freeze", "sheet.merge",
		"sheet.sort", "sheet.addTab", "sheet.deleteTab", "sheet.renameTab", "doc.append", "doc.replace")
}

// Bounds of one run on a sheet, the same as Hearth's.
const (
	maxReadCells  = 250000
	maxWriteCells = 100000
	chunkCells    = 2000
)

// scriptHost is the Host for a run in the file that is open: it reads the sheet or document in the window, keeps the script's edits as the sheet's own
// ops and sends them through the same door the editor's edits take when the run ends, so the page shows them and Save writes them.
type scriptHost struct {
	svc      *scriptSvc
	d        *Doc
	key      string
	path     string
	owner    string // whose small store the script has: the project, or an add-on
	tab0     string // the tab the person is looking at
	selected string
	hosts    []string

	body   string
	rev    int64
	grid   *sheets.Grid
	ops    []sheets.Op
	cells  int
	eval   map[string]*sheets.Eval
	docOps []json.RawMessage
}

// Open reads the file the run is in as it is now.
func (h *scriptHost) Open() error {
	h.d.mu.Lock()
	h.body, h.rev = h.d.Body, h.d.Rev
	kind := h.d.Kind
	h.d.mu.Unlock()
	switch kind {
	case KindSheet:
		g, err := sheets.Parse(h.body)
		if err != nil {
			return err
		}
		h.grid = g
	case KindDoc:
	default:
		return errors.New("scripts run in Documents and Sheets")
	}
	return nil
}

func (h *scriptHost) tab(name string) (*sheets.Grid, error) {
	if h.grid == nil {
		return nil, errors.New("this is not a sheet")
	}
	if name == "" {
		name = h.tab0
	}
	if name == "" {
		return h.grid, nil
	}
	t := h.grid.ByName(name)
	if t == nil {
		return nil, fmt.Errorf("there is no sheet named %q", name)
	}
	return t, nil
}

func (h *scriptHost) evalFor(t *sheets.Grid) *sheets.Eval {
	if h.eval == nil {
		h.eval = map[string]*sheets.Eval{}
	}
	if e, ok := h.eval[t.ID]; ok {
		return e
	}
	e := sheets.NewTabEval(h.grid, t.ID)
	h.eval[t.ID] = e
	return e
}

// apply records an op and changes the local copy, so a later read in the same run sees it.
func (h *scriptHost) apply(op sheets.Op) error {
	if err := h.grid.Apply(op); err != nil {
		return err
	}
	h.ops = append(h.ops, op)
	h.eval = nil
	return nil
}

func jsVal(v sheets.Val) any {
	switch v.K {
	case 0:
		return nil
	case 'n':
		if math.IsInf(v.N, 0) || math.IsNaN(v.N) {
			return "#NUM!"
		}
		return v.N
	case 'b':
		return v.N != 0
	case 'a':
		return "#VALUE!"
	}
	return v.S
}

// typed turns what a script passes for a cell into what a person would type.
func typed(v any) (string, error) {
	switch x := v.(type) {
	case nil:
		return "", nil
	case string:
		return x, nil
	case bool:
		if x {
			return "TRUE", nil
		}
		return "FALSE", nil
	case float64:
		if math.IsInf(x, 0) || math.IsNaN(x) {
			return "", errors.New("a number cell cannot hold Infinity or NaN")
		}
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	}
	return "", fmt.Errorf("a cell holds text, a number, true or false, not %T", v)
}

type rect struct{ R1, C1, R2, C2 int }

func (r rect) cells() int { return (r.R2 - r.R1 + 1) * (r.C2 - r.C1 + 1) }

func readRect(a []json.RawMessage, from int) (rect, error) {
	if len(a) < from+4 {
		return rect{}, errors.New("a range needs a first row and column and a last row and column")
	}
	var v [4]int
	for i := 0; i < 4; i++ {
		if err := json.Unmarshal(a[from+i], &v[i]); err != nil {
			return rect{}, errors.New("a range is whole numbers")
		}
	}
	r := rect{v[0], v[1], v[2], v[3]}
	if r.R1 < 0 || r.C1 < 0 || r.R2 < r.R1 || r.C2 < r.C1 || r.R2 >= sheets.MaxRows || r.C2 >= sheets.MaxCols {
		return rect{}, errors.New("that range is outside the sheet")
	}
	return r, nil
}

func str(a []json.RawMessage, i int) string {
	if i >= len(a) {
		return ""
	}
	var s string
	_ = json.Unmarshal(a[i], &s)
	return s
}

func (h *scriptHost) sheetCall(name string, a []json.RawMessage) (any, error) {
	if h.grid == nil {
		return nil, errors.New("this is not a sheet")
	}
	switch name {
	case "sheet.info":
		var out []map[string]any
		for _, t := range h.grid.All() {
			lr, lc := lastCell(t)
			out = append(out, map[string]any{"name": t.TabName(), "rows": t.Rows, "cols": t.Cols, "lastRow": lr, "lastCol": lc, "frozenRows": t.Fr, "frozenCols": t.Fc})
		}
		return map[string]any{"tabs": out, "active": h.activeName()}, nil
	case "sheet.addTab":
		n := str(a, 0)
		return nil, h.apply(sheets.Op{T: "addtab", Name: n, ID: newTabID(h.grid)})
	}
	t, err := h.tab(str(a, 0))
	if err != nil {
		return nil, err
	}
	switch name {
	case "sheet.read":
		r, err := readRect(a, 1)
		if err != nil {
			return nil, err
		}
		if r.cells() > maxReadCells {
			return nil, errors.New("that range is too large to read at once")
		}
		e := h.evalFor(t)
		vals, disp, forms := make([][]any, 0, r.R2-r.R1+1), make([][]string, 0, r.R2-r.R1+1), make([][]string, 0, r.R2-r.R1+1)
		for row := r.R1; row <= r.R2; row++ {
			vr, dr, fr := make([]any, 0, r.C2-r.C1+1), make([]string, 0, r.C2-r.C1+1), make([]string, 0, r.C2-r.C1+1)
			for col := r.C1; col <= r.C2; col++ {
				ad := sheets.Addr(row, col)
				v := e.Cell(ad)
				var f *sheets.Format
				form := ""
				if c := t.Cells[ad]; c != nil {
					f = c.F
					if strings.HasPrefix(c.V, "=") {
						form = c.V
					}
				}
				vr = append(vr, jsVal(v))
				dr = append(dr, sheets.Display(v, f))
				fr = append(fr, form)
			}
			vals, disp, forms = append(vals, vr), append(disp, dr), append(forms, fr)
		}
		return map[string]any{"values": vals, "display": disp, "formulas": forms}, nil
	case "sheet.setValues":
		if len(a) < 4 {
			return nil, errors.New("setValues needs a first row and column and the values")
		}
		var r0, c0 int
		var m [][]any
		if json.Unmarshal(a[1], &r0) != nil || json.Unmarshal(a[2], &c0) != nil || json.Unmarshal(a[3], &m) != nil || r0 < 0 || c0 < 0 {
			return nil, errors.New("setValues needs numbers and a grid of values")
		}
		var batch []sheets.SetCell
		flush := func() error {
			if len(batch) == 0 {
				return nil
			}
			err := h.apply(sheets.Op{T: "set", Tab: t.ID, Cells: batch})
			batch = nil
			return err
		}
		for i, row := range m {
			for j, v := range row {
				ad := sheets.Addr(r0+i, c0+j)
				if r0+i >= sheets.MaxRows || c0+j >= sheets.MaxCols {
					return nil, errors.New("that range is outside the sheet")
				}
				if h.cells++; h.cells > maxWriteCells {
					return nil, errors.New("the script wrote more than 100,000 cells in one run")
				}
				s, err := typed(v)
				if err != nil {
					return nil, err
				}
				batch = append(batch, sheets.SetCell{C: ad, V: &s})
				if len(batch) >= chunkCells {
					if err := flush(); err != nil {
						return nil, err
					}
				}
			}
		}
		return nil, flush()
	case "sheet.format":
		r, err := readRect(a, 1)
		if err != nil {
			return nil, err
		}
		if len(a) < 6 {
			return nil, errors.New("format needs a look")
		}
		patch := map[string]any{}
		if err := json.Unmarshal(a[5], &patch); err != nil {
			return nil, errors.New("format needs a look")
		}
		return nil, h.formatRect(t, r, patch)
	case "sheet.clear":
		r, err := readRect(a, 1)
		if err != nil {
			return nil, err
		}
		what := str(a, 5)
		if r.cells() > maxWriteCells {
			return nil, errors.New("that range is too large to clear at once")
		}
		var batch []sheets.SetCell
		for ad, c := range t.Cells {
			row, col, ok := sheets.ParseAddr(ad)
			if !ok || row < r.R1 || row > r.R2 || col < r.C1 || col > r.C2 || c == nil {
				continue
			}
			sc := sheets.SetCell{C: ad}
			if what == "all" || what == "content" {
				empty := ""
				sc.V = &empty
			}
			if what == "all" || what == "format" {
				sc.F = json.RawMessage("null")
			}
			batch = append(batch, sc)
		}
		return nil, h.applyBatches(t, batch)
	case "sheet.note":
		ad := str(a, 1)
		if _, _, ok := sheets.ParseAddr(ad); !ok {
			return nil, errors.New("that is not a cell")
		}
		return nil, h.apply(sheets.Op{T: "note", Tab: t.ID, ID: ad, Note: str(a, 2)})
	case "sheet.insert", "sheet.delete":
		var at, n int
		if len(a) < 4 || json.Unmarshal(a[2], &at) != nil || json.Unmarshal(a[3], &n) != nil || at < 0 || n < 1 || n > 10000 {
			return nil, errors.New("that needs a place and a count")
		}
		ax := str(a, 1)
		if ax != "r" && ax != "c" {
			return nil, errors.New("rows or columns")
		}
		t0 := "ins"
		if name == "sheet.delete" {
			t0 = "del"
		}
		return nil, h.apply(sheets.Op{T: t0, Tab: t.ID, Axis: ax, At: at, N: n})
	case "sheet.freeze":
		var rows, cols int
		if len(a) < 3 || json.Unmarshal(a[1], &rows) != nil || json.Unmarshal(a[2], &cols) != nil {
			return nil, errors.New("freeze needs rows and columns")
		}
		return nil, h.apply(sheets.Op{T: "freeze", Tab: t.ID, Rows: rows, Cols: cols})
	case "sheet.merge":
		r, err := readRect(a, 1)
		if err != nil {
			return nil, err
		}
		var un bool
		if len(a) > 5 {
			_ = json.Unmarshal(a[5], &un)
		}
		return nil, h.apply(sheets.Op{T: "merge", Tab: t.ID, Merge: &sheets.Merge{R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2}, Un: un})
	case "sheet.sort":
		r, err := readRect(a, 1)
		if err != nil {
			return nil, err
		}
		var keys []sheets.SortKey
		var header bool
		if len(a) < 6 || json.Unmarshal(a[5], &keys) != nil {
			return nil, errors.New("sort needs keys")
		}
		if len(a) > 6 {
			_ = json.Unmarshal(a[6], &header)
		}
		return nil, h.apply(sheets.Op{T: "sort", Tab: t.ID, Merge: &sheets.Merge{R1: r.R1, C1: r.C1, R2: r.R2, C2: r.C2}, Keys: keys, Header: header})
	case "sheet.deleteTab":
		return nil, h.apply(sheets.Op{T: "deltab", Tab: t.ID})
	case "sheet.renameTab":
		return nil, h.apply(sheets.Op{T: "rntab", Tab: t.ID, Name: str(a, 1)})
	}
	return nil, errors.New("unknown call " + name)
}

func (h *scriptHost) activeName() string {
	if h.tab0 != "" {
		return h.tab0
	}
	return h.grid.TabName()
}

func (h *scriptHost) applyBatches(t *sheets.Grid, all []sheets.SetCell) error {
	for len(all) > 0 {
		n := min(chunkCells, len(all))
		if h.cells += n; h.cells > maxWriteCells {
			return errors.New("the script changed more than 100,000 cells in one run")
		}
		if err := h.apply(sheets.Op{T: "set", Tab: t.ID, Cells: all[:n]}); err != nil {
			return err
		}
		all = all[n:]
	}
	return nil
}

var formatKeys = map[string]bool{"b": true, "i": true, "u": true, "st": true, "bg": true, "fg": true, "al": true, "va": true, "wr": true, "sz": true, "ff": true, "fmt": true, "ind": true, "rot": true, "hr": true, "dir": true}

// formatRect merges a look into every cell of a block, keeping what each cell already has.
func (h *scriptHost) formatRect(t *sheets.Grid, r rect, patch map[string]any) error {
	for k := range patch {
		if !formatKeys[k] {
			return fmt.Errorf("%q is not something a cell can be set to", k)
		}
	}
	if r.cells() > maxWriteCells {
		return errors.New("that range is too large to format at once")
	}
	var batch []sheets.SetCell
	for row := r.R1; row <= r.R2; row++ {
		for col := r.C1; col <= r.C2; col++ {
			ad := sheets.Addr(row, col)
			cur := map[string]any{}
			if c := t.Cells[ad]; c != nil && c.F != nil {
				b, _ := json.Marshal(c.F)
				_ = json.Unmarshal(b, &cur)
			}
			for k, v := range patch {
				if v == nil || v == "" || v == false || v == float64(0) {
					delete(cur, k)
				} else {
					cur[k] = v
				}
			}
			b, _ := json.Marshal(cur)
			if len(cur) == 0 {
				b = []byte("null")
			}
			batch = append(batch, sheets.SetCell{C: ad, F: json.RawMessage(b)})
		}
	}
	return h.applyBatches(t, batch)
}

func lastCell(t *sheets.Grid) (row, col int) {
	for ad, c := range t.Cells {
		if c == nil || c.V == "" {
			continue
		}
		r, cl, ok := sheets.ParseAddr(ad)
		if !ok {
			continue
		}
		row, col = max(row, r+1), max(col, cl+1)
	}
	return
}

func newTabID(g *sheets.Grid) string {
	for i := len(g.Tabs) + 1; ; i++ {
		id := "t" + strconv.Itoa(i)
		if g.Tab(id) == nil {
			return id
		}
	}
}

// Call is the bridge the runtime hands calls to once the scope is checked.
func (h *scriptHost) Call(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	var a []json.RawMessage
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, errors.New("bad arguments")
		}
	}
	st := h.svc.st
	switch name {
	case "session.user":
		return map[string]string{"name": "You", "id": meID}, nil
	case "store.get":
		return st.kvGet(h.key, h.path, h.owner, str(a, 0)), nil
	case "store.set":
		if len(a) < 2 {
			return nil, errors.New("set needs a key and a value")
		}
		var v any
		_ = json.Unmarshal(a[1], &v)
		return nil, st.kvSet(h.key, h.path, h.owner, str(a, 0), v)
	case "store.delete":
		st.kvDelete(h.key, h.path, h.owner, str(a, 0))
		return nil, nil
	case "store.keys":
		return st.kvKeys(h.key, h.path, h.owner), nil
	case "doc.info":
		h.d.mu.Lock()
		title, kind := h.d.Title, h.d.Kind
		h.d.mu.Unlock()
		k := "doc"
		if kind == KindSheet {
			k = "sheet"
		}
		return map[string]any{"kind": k, "title": title, "activeTab": h.tab0, "selection": h.selected, "id": h.d.ID}, nil
	case "doc.text":
		return h.docText()
	case "doc.append":
		return h.docAppend(str(a, 0))
	case "doc.replace":
		var all bool
		if len(a) > 2 {
			_ = json.Unmarshal(a[2], &all)
		}
		return h.docReplace(str(a, 0), str(a, 1), all)
	case "net.get":
		return h.netCall(ctx, "GET", str(a, 0), "", "")
	}
	if !strings.HasPrefix(name, "sheet.") {
		return nil, errors.New("unknown call " + name)
	}
	return h.sheetCall(name, a)
}

func (h *scriptHost) docText() (any, error) {
	if h.grid != nil {
		return nil, errors.New("a sheet has no text; read its cells")
	}
	return plainText(h.body)
}

func (h *scriptHost) docOp(op json.RawMessage) error {
	var o struct {
		Doc json.RawMessage `json:"doc"`
	}
	if err := json.Unmarshal(op, &o); err != nil || len(o.Doc) == 0 {
		return errors.New("that edit has no document")
	}
	h.body = string(o.Doc)
	h.docOps = append(h.docOps, op)
	return nil
}

func (h *scriptHost) docAppend(text string) (any, error) {
	if h.grid != nil {
		return nil, errors.New("a sheet has no text; set its cells")
	}
	if len(text) > 1<<20 {
		return nil, errors.New("that is too much text for one append")
	}
	op, err := planAppend(h.body, text)
	if err != nil {
		return nil, err
	}
	return nil, h.docOp(op)
}

func (h *scriptHost) docReplace(find, with string, all bool) (any, error) {
	if h.grid != nil {
		return nil, errors.New("a sheet has no text; set its cells")
	}
	if find == "" {
		return nil, errors.New("replace needs text to find")
	}
	op, n, err := planReplace(h.body, find, with, all)
	if err != nil {
		return nil, err
	}
	if n == 0 || op == nil {
		return 0, nil
	}
	return n, h.docOp(op)
}

// Commit sends the edits of the run to the file in the window, the way the editor sends its own. It returns how many edits were applied; an error says
// the rest were not.
func (h *scriptHost) Commit() (int, error) {
	if h.grid != nil {
		return h.svc.commitSheet(h.d, h.rev, h.ops)
	}
	return h.svc.commitDoc(h.d, h.rev, h.docOps)
}

// netCall calls a web address the person allowed the host of. A page that answers with anything but a success is an error the script can read.
func (h *scriptHost) netCall(ctx context.Context, method, raw, body, ctype string) (any, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return nil, errors.New("that is not a web address")
	}
	ok := false
	for _, host := range h.hosts {
		if strings.EqualFold(strings.TrimSpace(host), u.Hostname()) {
			ok = true
		}
	}
	if !ok {
		return nil, fmt.Errorf("you have not allowed this script to call %s; add the host under Extensions, Script permissions", u.Hostname())
	}
	b, ct, err := callWeb(ctx, method, raw, body, ctype, 1<<20)
	if err != nil {
		return nil, errors.New("that address could not be fetched")
	}
	return map[string]any{"body": string(b), "type": ct}, nil
}
