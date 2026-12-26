package office

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/patrickryan01/halyard/internal/office/scripting"
	"github.com/patrickryan01/halyard/internal/office/sheets"
)

// localScopes are the scopes a file on this computer has: Hearth's task records are not here.
var localScopes = []string{scripting.ScopeDocRead, scripting.ScopeDocWrite, scripting.ScopeFetch, scripting.ScopeUI}

func localScope(s string) bool {
	for _, x := range localScopes {
		if x == s {
			return true
		}
	}
	return false
}

// Sources a run can come from, the same words Hearth uses.
const (
	srcEditor = "editor"
	srcMenu   = "menu"
	srcDialog = "dialog"
	srcOpen   = "open"
	srcEdit   = "edit"
	srcChange = "change"
	srcTime   = "time"
	srcCustom = "custom"
	srcAddon  = "addon"
)

// scriptSvc runs scripts on the files that are open.
type scriptSvc struct {
	st    *scriptStore
	s     *Server
	limit scriptRate
	stop  chan struct{}
}

func newScriptSvc(s *Server, dir string) *scriptSvc {
	v := &scriptSvc{st: newScriptStore(dir), s: s, stop: make(chan struct{})}
	go func() {
		scripting.Warm()
	}()
	go v.loop()
	return v
}

func (v *scriptSvc) close() {
	select {
	case <-v.stop:
	default:
		close(v.stop)
	}
}

type runIn struct {
	Function  string
	Args      []any
	Source    string
	Tab       string
	Selection string
	Simple    bool
}

type scriptOutcome struct {
	scripting.Result
	Applied int      `json:"applied"`
	Granted []string `json:"granted"`
}

func (v *scriptSvc) host(d *Doc, key, path, owner string, tab, sel string, hosts []string) (*scriptHost, error) {
	h := &scriptHost{svc: v, d: d, key: key, path: path, owner: owner, tab0: tab, selected: sel, hosts: hosts}
	if err := h.Open(); err != nil {
		return nil, err
	}
	return h, nil
}

func limitsFor(source string) scripting.Limits {
	switch source {
	case srcOpen, srcEdit, srcChange, srcTime, srcAddon:
		return scripting.LimitsTrigger
	case srcCustom:
		return scripting.LimitsFunc
	}
	return scripting.LimitsMenu
}

func (v *scriptSvc) pathOf(d *Doc) (string, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return keyFor(d.Path, d.ID), d.Path
}

// commitSheet sends a run's edits to the open sheet, rebasing each over what the person did while the script ran.
func (v *scriptSvc) commitSheet(d *Doc, base int64, ops []sheets.Op) (int, error) {
	applied := 0
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, o := range ops {
		op, err := json.Marshal(o)
		if err != nil {
			return applied, err
		}
		if base > d.Rev {
			return applied, errors.New("the sheet moved while the script ran")
		}
		if base < d.Rev {
			var missed []Logged
			for _, l := range d.log {
				if l.Rev > base {
					missed = append(missed, l)
				}
			}
			if len(missed) == 0 || missed[0].Rev != base+1 {
				return applied, errors.New("the sheet changed too much while the script ran; run it again")
			}
			for _, m := range missed {
				if op, err = transformOp(d.Kind, op, m.Op); err != nil {
					return applied, err
				}
			}
		}
		nb, err := applyOp(d.Kind, d.Body, op)
		if err != nil {
			return applied, err
		}
		d.Body = nb
		d.Rev++
		d.Version++
		d.Edited = time.Now()
		d.log = append(d.log, Logged{Rev: d.Rev, By: "local", Op: op})
		if len(d.log) > 2000 {
			d.log = d.log[len(d.log)-2000:]
		}
		base = d.Rev
		applied++
	}
	if applied > 0 {
		d.Dirty = !equalBody(d)
		v.s.armAutosave(d)
	}
	return applied, nil
}

// commitDoc sends a run's edits to the open document. The editor's steps cannot be rebased here, so a document the person typed in while the script ran
// is not touched, and the script is asked to run again.
func (v *scriptSvc) commitDoc(d *Doc, base int64, ops []json.RawMessage) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(ops) == 0 {
		return 0, nil
	}
	if base != d.Rev {
		return 0, errors.New("the document changed while the script ran; run it again")
	}
	applied := 0
	for _, raw := range ops {
		var op struct {
			Steps  []json.RawMessage `json:"steps"`
			Doc    json.RawMessage   `json:"doc"`
			Client string            `json:"client"`
		}
		if err := json.Unmarshal(raw, &op); err != nil || len(op.Steps) == 0 || len(op.Doc) == 0 {
			return applied, errors.New("that edit has no steps")
		}
		d.Body = string(op.Doc)
		d.Rev++
		d.Version++
		d.Edited = time.Now()
		kept, _ := json.Marshal(struct {
			Steps  []json.RawMessage `json:"steps"`
			Client string            `json:"client"`
		}{op.Steps, op.Client})
		d.log = append(d.log, Logged{Rev: d.Rev, By: "local", Op: kept})
		if len(d.log) > 2000 {
			d.log = d.log[len(d.log)-2000:]
		}
		applied++
	}
	d.Dirty = !equalBody(d)
	v.s.armAutosave(d)
	return applied, nil
}

func equalBody(d *Doc) bool { return reflect.DeepEqual(parseBody(d.Body), d.saved) }

// run runs one function of the file's project.
func (v *scriptSvc) run(ctx context.Context, d *Doc, in runIn) (*scriptOutcome, error) {
	key, path := v.pathOf(d)
	p, ok := v.st.project(key, path)
	if !ok {
		return nil, errScriptNone
	}
	granted := setOf(p.Granted)
	allowed := granted
	if in.Simple {
		allowed = map[string]bool{}
		for _, sc := range []string{scripting.ScopeDocRead, scripting.ScopeDocWrite, scripting.ScopeUI} {
			if granted[sc] {
				allowed[sc] = true
			}
		}
	}
	h, err := v.host(d, key, path, "project", in.Tab, in.Selection, p.Hosts)
	if err != nil {
		return nil, err
	}
	res := scripting.Run(ctx, scripting.Request{Files: p.Files, Function: in.Function, Args: in.Args, Granted: allowed, Host: h, Limits: limitsFor(in.Source)})
	out := &scriptOutcome{Result: res}
	if res.Err == nil {
		n, cerr := h.Commit()
		out.Applied = n
		if cerr != nil {
			out.Err = &scripting.RunError{Kind: scripting.ErrKindScript, Message: "the file could not take the script's changes: " + cerr.Error()}
		}
	}
	out.Granted = sortedKeys(granted)
	v.st.recordRun(key, path, in.Source, in.Function, out.Result)
	return out, nil
}

func sortedKeys(m map[string]bool) []string {
	out := []string{}
	for k, ok := range m {
		if ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

var funcRE = regexp.MustCompile(`(?m)^\s*(?:async\s+)?function\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*\(`)

// functionsOf lists the top level functions of a project, for the Run picker. A name ending in an underscore is private, as in Apps Script.
func functionsOf(files []scripting.File) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, f := range files {
		for _, m := range funcRE.FindAllStringSubmatch(f.Code, -1) {
			n := m[1]
			if n[len(n)-1] == '_' || seen[n] {
				continue
			}
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// scriptRate keeps a flood of edit events from becoming a flood of runs: 30 a minute for one file.
type scriptRate struct {
	mu sync.Mutex
	at map[string][]time.Time
}

func (r *scriptRate) allow(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.at == nil {
		r.at = map[string][]time.Time{}
	}
	now := time.Now()
	keep := r.at[key][:0]
	for _, t := range r.at[key] {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) >= 30 {
		r.at[key] = keep
		return false
	}
	r.at[key] = append(keep, now)
	return true
}

// ---- triggers ----

const (
	evOpen   = "open"
	evEdit   = "edit"
	evChange = "change"
	evTime   = "time"

	maxTriggerFailures = 10
)

var funcName = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]{0,79}$`)
var minuteSteps = map[int]bool{1: true, 5: true, 10: true, 15: true, 30: true}

type scriptTrigger struct {
	ID        string     `json:"id"`
	Principal string     `json:"principal"`
	Event     string     `json:"event"`
	Function  string     `json:"function"`
	Every     string     `json:"every,omitempty"`
	Interval  int        `json:"interval,omitempty"`
	AtHour    int        `json:"atHour,omitempty"`
	Weekday   int        `json:"weekday,omitempty"`
	Monthday  int        `json:"monthday,omitempty"`
	Zone      string     `json:"zone,omitempty"`
	NextRun   *time.Time `json:"nextRun,omitempty"`
	Failures  int        `json:"failures"`
	Enabled   bool       `json:"enabled"`
	Note      string     `json:"note,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

func (t *scriptTrigger) validate() error {
	if !funcName.MatchString(t.Function) {
		return fmt.Errorf("%w: name the function to run", errScriptBad)
	}
	switch t.Event {
	case evOpen, evEdit, evChange:
		if t.Every != "" {
			return fmt.Errorf("%w: only a time trigger has a schedule", errScriptBad)
		}
		return nil
	case evTime:
	default:
		return fmt.Errorf("%w: the events are open, edit, change and time", errScriptBad)
	}
	if t.Zone == "" {
		t.Zone = time.Local.String()
		if t.Zone == "Local" {
			t.Zone = "UTC"
		}
	}
	if _, err := time.LoadLocation(t.Zone); err != nil {
		return fmt.Errorf("%w: that is not a time zone", errScriptBad)
	}
	switch t.Every {
	case "minutes":
		if !minuteSteps[t.Interval] {
			return fmt.Errorf("%w: every 1, 5, 10, 15 or 30 minutes", errScriptBad)
		}
	case "hour":
		if t.Interval < 1 || t.Interval > 12 {
			return fmt.Errorf("%w: every 1 to 12 hours", errScriptBad)
		}
	case "day", "week", "month":
		if t.AtHour < 0 || t.AtHour > 23 {
			return fmt.Errorf("%w: an hour from 0 to 23", errScriptBad)
		}
		if t.Every == "week" && (t.Weekday < 0 || t.Weekday > 6) {
			return fmt.Errorf("%w: a weekday from 0 (Sunday) to 6", errScriptBad)
		}
		if t.Every == "month" && (t.Monthday < 1 || t.Monthday > 28) {
			return fmt.Errorf("%w: a day of the month from 1 to 28", errScriptBad)
		}
	default:
		return fmt.Errorf("%w: every minutes, hour, day, week or month", errScriptBad)
	}
	return nil
}

// schedule is the first moment after from that the schedule is due, read on the clock of the trigger's own zone.
func (t *scriptTrigger) schedule(from time.Time) time.Time {
	loc, err := time.LoadLocation(t.Zone)
	if err != nil {
		loc = time.UTC
	}
	f := from.In(loc)
	switch t.Every {
	case "minutes":
		step := time.Duration(t.Interval) * time.Minute
		return f.Truncate(step).Add(step).UTC()
	case "hour":
		return f.Truncate(time.Hour).Add(time.Duration(t.Interval) * time.Hour).UTC()
	case "day":
		n := time.Date(f.Year(), f.Month(), f.Day(), t.AtHour, 0, 0, 0, loc)
		for !n.After(f) {
			n = time.Date(n.Year(), n.Month(), n.Day()+1, t.AtHour, 0, 0, 0, loc)
		}
		return n.UTC()
	case "week":
		n := time.Date(f.Year(), f.Month(), f.Day(), t.AtHour, 0, 0, 0, loc)
		for int(n.Weekday()) != t.Weekday || !n.After(f) {
			n = time.Date(n.Year(), n.Month(), n.Day()+1, t.AtHour, 0, 0, 0, loc)
		}
		return n.UTC()
	case "month":
		n := time.Date(f.Year(), f.Month(), t.Monthday, t.AtHour, 0, 0, 0, loc)
		for !n.After(f) {
			n = time.Date(n.Year(), n.Month()+1, t.Monthday, t.AtHour, 0, 0, 0, loc)
		}
		return n.UTC()
	}
	return from.Add(24 * time.Hour)
}

func (v *scriptSvc) addTrigger(d *Doc, t scriptTrigger) (*scriptTrigger, error) {
	if err := t.validate(); err != nil {
		return nil, err
	}
	key, path := v.pathOf(d)
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	p := v.st.loadLocked(key, path)
	if p.Version == 0 {
		return nil, errScriptNone
	}
	if len(p.Triggers) >= 20 {
		return nil, fmt.Errorf("%w: at most 20 triggers", errScriptBad)
	}
	t.ID, t.Principal, t.Enabled, t.CreatedAt = newID(), meID, true, time.Now().UTC()
	t.NextRun = nil
	if t.Event == evTime {
		nx := t.schedule(time.Now())
		t.NextRun = &nx
	}
	p.Triggers = append(p.Triggers, &t)
	v.st.saveLocked(key, p)
	return &t, nil
}

func (v *scriptSvc) removeTrigger(d *Doc, id string) error {
	key, path := v.pathOf(d)
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	p := v.st.loadLocked(key, path)
	for i, t := range p.Triggers {
		if t.ID == id {
			p.Triggers = append(p.Triggers[:i], p.Triggers[i+1:]...)
			v.st.saveLocked(key, p)
			return nil
		}
	}
	return errScriptNone
}

func (v *scriptSvc) triggerResult(key, path, id string, ok bool) (disabled bool) {
	v.st.mu.Lock()
	defer v.st.mu.Unlock()
	p := v.st.loadLocked(key, path)
	for _, t := range p.Triggers {
		if t.ID != id {
			continue
		}
		if ok {
			t.Failures = 0
		} else if t.Failures++; t.Failures >= maxTriggerFailures {
			t.Enabled, disabled = false, true
		}
		v.st.saveLocked(key, p)
	}
	return
}

// event handles what the page tells the server: the person opened the file or edited a cell. It runs the reserved simple function (onOpen, onEdit) with the
// simple limits and every installable trigger for the event, then the installed add-ons'. A run from a script's own edit never comes here, so an onEdit that
// writes cells does not call itself.
func (v *scriptSvc) event(ctx context.Context, d *Doc, event, tab string, data map[string]any) ([]*scriptOutcome, []json.RawMessage) {
	key, path := v.pathOf(d)
	var outs []*scriptOutcome
	menus := []json.RawMessage{}
	arg := map[string]any{"user": map[string]string{"name": "You", "id": meID}}
	for k, x := range data {
		arg[k] = x
	}
	collect := func(o *scriptOutcome) {
		for _, raw := range o.UI {
			var u struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(raw, &u) == nil && u.Type == "menu" {
				menus = append(menus, raw)
			}
		}
	}
	if p, ok := v.st.project(key, path); ok && v.limit.allow(key+"|"+event) {
		have := setOf(functionsOf(p.Files))
		reserved := map[string]string{evOpen: "onOpen", evEdit: "onEdit"}[event]
		if reserved != "" && have[reserved] {
			if o, err := v.run(ctx, d, runIn{Function: reserved, Args: []any{arg}, Source: event, Tab: tab, Simple: true}); err == nil {
				outs = append(outs, o)
				collect(o)
			}
		}
		for _, t := range p.Triggers {
			if t.Event != event || !t.Enabled || !have[t.Function] {
				continue
			}
			o, err := v.run(ctx, d, runIn{Function: t.Function, Args: []any{arg}, Source: event, Tab: tab})
			if err != nil {
				continue
			}
			v.triggerResult(key, path, t.ID, o.Err == nil)
			outs = append(outs, o)
			collect(o)
		}
	}
	// the installed add-ons' own reserved functions
	fn := map[string]string{evOpen: "onOpen", evEdit: "onEdit", "install": "onInstall"}[event]
	if fn != "" {
		for _, ad := range v.installedFor(d) {
			if !setOf(functionsOf(ad.Files))[fn] {
				continue
			}
			o, err := v.runAddon(ctx, d, ad, runIn{Function: fn, Args: []any{arg}, Source: event, Tab: tab, Simple: true})
			if err != nil {
				continue
			}
			var items []json.RawMessage
			for _, raw := range o.UI {
				var u struct {
					Type  string            `json:"type"`
					Items []json.RawMessage `json:"items"`
				}
				if json.Unmarshal(raw, &u) == nil && u.Type == "menu" {
					items = append(items, u.Items...)
				}
			}
			if len(items) > 0 {
				m, _ := json.Marshal(map[string]any{"type": "menu", "name": ad.Name, "addon": ad.ID, "items": items})
				menus = append(menus, m)
			}
			outs = append(outs, o)
		}
	}
	return outs, menus
}

// loop runs the time triggers of the files that are open, every half minute: a file on this computer has no server to run them while it is shut, so a
// trigger runs while Halyard has the file open.
func (v *scriptSvc) loop() {
	tk := time.NewTicker(30 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-v.stop:
			return
		case <-tk.C:
			v.runDue(context.Background())
		}
	}
}

func (v *scriptSvc) runDue(ctx context.Context) {
	v.s.mu.Lock()
	docs := make([]*Doc, 0, len(v.s.docs))
	for _, d := range v.s.docs {
		docs = append(docs, d)
	}
	v.s.mu.Unlock()
	for _, d := range docs {
		if d.Kind != KindSheet && d.Kind != KindDoc {
			continue
		}
		key, path := v.pathOf(d)
		type due struct{ id, fn string }
		var ds []due
		v.st.mu.Lock()
		p := v.st.loadLocked(key, path)
		now := time.Now()
		for _, t := range p.Triggers {
			if t.Event == evTime && t.Enabled && t.NextRun != nil && !t.NextRun.After(now) {
				nx := t.schedule(now)
				t.NextRun = &nx
				ds = append(ds, due{t.ID, t.Function})
			}
		}
		if len(ds) > 0 {
			v.st.saveLocked(key, p)
		}
		v.st.mu.Unlock()
		for _, x := range ds {
			o, err := v.run(ctx, d, runIn{Function: x.fn, Args: []any{map[string]any{"triggerUid": x.id, "time": time.Now().UTC().Format(time.RFC3339)}}, Source: srcTime})
			v.triggerResult(key, path, x.id, err == nil && o.Err == nil)
		}
	}
}

// ---- custom functions ----

var reservedFuncs = map[string]bool{"ONOPEN": true, "ONEDIT": true, "ONINSTALL": true, "ONCHANGE": true, "ONSELECTIONCHANGE": true}

func (v *scriptSvc) customNames(d *Doc) []string {
	key, path := v.pathOf(d)
	seen := map[string]bool{}
	out := []string{}
	add := func(files []scripting.File) {
		for _, f := range functionsOf(files) {
			if u := strings.ToUpper(f); !reservedFuncs[u] && !seen[u] {
				seen[u] = true
				out = append(out, f)
			}
		}
	}
	if p, ok := v.st.project(key, path); ok {
		add(p.Files)
	}
	for _, ad := range v.installedFor(d) {
		add(ad.Files)
	}
	return out
}

var errNoFunction = errors.New("there is no such function")

// runCustom runs a function for a cell. It reads the sheet and nothing else: a function in a cell can change nothing and can reach nothing the sheet does not hold.
func (v *scriptSvc) runCustom(ctx context.Context, d *Doc, name string, args []string) ([][]any, error) {
	find := func(files []scripting.File) string {
		for _, f := range functionsOf(files) {
			if strings.EqualFold(f, name) && !reservedFuncs[strings.ToUpper(f)] {
				return f
			}
		}
		return ""
	}
	key, path := v.pathOf(d)
	var files []scripting.File
	var fn, owner string
	if p, ok := v.st.project(key, path); ok {
		if fn = find(p.Files); fn != "" {
			files, owner = p.Files, "project"
		}
	}
	if fn == "" {
		for _, ad := range v.installedFor(d) {
			if f := find(ad.Files); f != "" && setOf(ad.Granted)[scripting.ScopeDocRead] {
				fn, files, owner = f, ad.Files, "addon:"+ad.ID
				break
			}
		}
	}
	if fn == "" {
		return nil, errNoFunction
	}
	vals := make([]any, len(args))
	for i, a := range args {
		if err := json.Unmarshal([]byte(a), &vals[i]); err != nil {
			return nil, errScriptBad
		}
	}
	h, err := v.host(d, key, path, owner, "", "", nil)
	if err != nil {
		return nil, err
	}
	res := scripting.Run(ctx, scripting.Request{Files: files, Function: fn, Args: vals, Granted: map[string]bool{scripting.ScopeDocRead: true}, Host: h, Limits: scripting.LimitsFunc})
	if owner == "project" {
		v.st.recordRun(key, path, srcCustom, fn, res)
	}
	if res.Err != nil {
		return nil, errors.New(res.Err.Message)
	}
	return rowsOf(res.Value), nil
}

func rowsOf(raw json.RawMessage) [][]any {
	if len(raw) == 0 {
		return [][]any{{nil}}
	}
	var x any
	if json.Unmarshal(raw, &x) != nil {
		return [][]any{{nil}}
	}
	list, ok := x.([]any)
	if !ok {
		return [][]any{{scalar(x)}}
	}
	var rows [][]any
	for _, e := range list {
		if row, ok := e.([]any); ok {
			r := make([]any, len(row))
			for i, c := range row {
				r[i] = scalar(c)
			}
			rows = append(rows, r)
		} else {
			rows = append(rows, []any{scalar(e)})
		}
		if len(rows) >= 5000 {
			break
		}
	}
	if len(rows) == 0 {
		return [][]any{{nil}}
	}
	return rows
}

func scalar(x any) any {
	switch y := x.(type) {
	case nil, float64, bool, string:
		return y
	}
	b, _ := json.Marshal(x)
	return string(b)
}

// callWeb is a script's call to a web address: a page only, the size capped, the time capped by the client.
func callWeb(ctx context.Context, method, raw, body, ctype string, max int64) ([]byte, string, error) {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, raw, rd)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Halyard")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := web.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("the site answered %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(b)) > max {
		b = b[:max]
	}
	return b, resp.Header.Get("Content-Type"), nil
}

// resolverFor is the resolver a sheet's formulas use: the one for the web, plus the functions the sheet's script defines, so a file written out shows what the page shows.
func (v *scriptSvc) resolverFor(d *Doc, g *sheets.Grid) *sheets.Resolver {
	r := *localResolver
	r.Custom = func(ctx context.Context, name string, args []string) ([][]any, error) {
		return v.runCustom(ctx, d, name, args)
	}
	for _, n := range v.customNames(d) {
		if usesFunction(g, n) {
			r.Customs = append(r.Customs, n)
		}
	}
	return &r
}

// usesFunction says whether any formula of the sheet calls the function.
func usesFunction(g *sheets.Grid, name string) bool {
	call := strings.ToUpper(name) + "("
	for _, t := range g.All() {
		for _, c := range t.Cells {
			if c != nil && strings.HasPrefix(c.V, "=") && strings.Contains(strings.ToUpper(c.V), call) {
				return true
			}
		}
	}
	return false
}

// svcRekey gives a file saved under a new name the scripts of the old one.
func (d *Doc) svcRekey(oldKey, newPath string) {
	if d.svc == nil {
		return
	}
	d.svc.st.rekey(oldKey, keyFor(newPath, d.ID), newPath)
}
