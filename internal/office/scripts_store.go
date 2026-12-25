package office

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/patrickryan01/halyard/internal/office/scripting"
)

// Scripts on a file that lives on this computer. The file itself is a .xlsx or a .docx and holds no script, so a file's scripts live beside Halyard's
// own data, in one small file per document named for the document's path. Add-ons are the person's own: they publish a project as an add-on and
// install it, and the same list is there in every file they open. Everything is one person, so there is no sign-in and no sharing; what is kept is
// what Hearth keeps (the project, the grants, the triggers, the runs and the script's own store), in the same shapes, so the editor page is the same page.

var (
	errScriptStale = errors.New("someone saved the scripts after you opened them; reload to see their changes")
	errScriptBad   = errors.New("bad request")
	errScriptNone  = errors.New("there is no script here yet")
)

// me is the one person, as a script sees them.
const meID = "local"

type scriptRun struct {
	ID         int64           `json:"id"`
	Function   string          `json:"function"`
	Source     string          `json:"source"`
	OK         bool            `json:"ok"`
	ErrorKind  string          `json:"errorKind,omitempty"`
	ErrorText  string          `json:"errorText,omitempty"`
	DurationMS int             `json:"durationMs"`
	Calls      int             `json:"calls"`
	Logs       []scripting.Log `json:"logs"`
	By         string          `json:"by"`
	At         time.Time       `json:"at"`
}

// scriptProject is everything kept for one file.
type scriptProject struct {
	Path     string                     `json:"path,omitempty"`
	Version  int                        `json:"version"`
	Files    []scripting.File           `json:"files"`
	Granted  []string                   `json:"granted"`
	Hosts    []string                   `json:"hosts"`
	Triggers []*scriptTrigger           `json:"triggers"`
	KV       map[string]json.RawMessage `json:"kv"`
	Runs     []scriptRun                `json:"runs"`
	NextRun  int64                      `json:"nextRun"`
}

type addon struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Version     int              `json:"version"`
	RunsIn      []string         `json:"runsIn"`
	Scopes      []string         `json:"scopes"`
	Withdrawn   bool             `json:"withdrawn,omitempty"`
	UpdatedAt   time.Time        `json:"updatedAt"`
	Files       []scripting.File `json:"files"`
	// the person's own install of it
	Installed bool                       `json:"installed"`
	Granted   []string                   `json:"granted,omitempty"`
	Hosts     []string                   `json:"hosts,omitempty"`
	KV        map[string]json.RawMessage `json:"kv,omitempty"`
}

type addonFile struct {
	Addons []*addon `json:"addons"`
}

type scriptStore struct {
	mu    sync.Mutex
	dir   string // empty keeps everything for this run only
	proj  map[string]*scriptProject
	addon addonFile
	frame map[string]frame
}

type frame struct {
	html string
	exp  time.Time
}

func newScriptStore(dir string) *scriptStore {
	st := &scriptStore{proj: map[string]*scriptProject{}, frame: map[string]frame{}}
	if dir != "" {
		st.dir = filepath.Join(dir, "scripts") // made when the first script is saved, so a file nobody scripted leaves nothing behind
		if b, err := os.ReadFile(filepath.Join(st.dir, "addons.json")); err == nil {
			_ = json.Unmarshal(b, &st.addon)
		}
	}
	return st
}

// keyOf names a document's project: a saved file by its path, an unsaved one by its window until it has a path.
func keyOf(d *Doc) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return keyFor(d.Path, d.ID)
}

func keyFor(path, id string) string {
	if path == "" {
		return "new-" + id
	}
	h := sha256.Sum256([]byte(filepath.Clean(path)))
	return hex.EncodeToString(h[:12])
}

func (st *scriptStore) file(key string) string { return filepath.Join(st.dir, key+".json") }

func (st *scriptStore) writeLocked(path string, v any) {
	if st.dir == "" {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	_ = os.MkdirAll(st.dir, 0o700)
	_ = writeFile(path, b)
}

// load reads a project, from memory or from its file. It never returns nil: a file with no script is an empty project at version 0.
func (st *scriptStore) loadLocked(key, path string) *scriptProject {
	if p, ok := st.proj[key]; ok {
		return p
	}
	p := &scriptProject{}
	if st.dir != "" {
		if b, err := os.ReadFile(st.file(key)); err == nil {
			_ = json.Unmarshal(b, p)
		}
	}
	if p.KV == nil {
		p.KV = map[string]json.RawMessage{}
	}
	if path != "" {
		p.Path = path
	}
	st.proj[key] = p
	return p
}

func (st *scriptStore) saveLocked(key string, p *scriptProject) {
	st.writeLocked(st.file(key), p)
}

func (st *scriptStore) saveAddonsLocked() {
	st.writeLocked(filepath.Join(st.dir, "addons.json"), &st.addon)
}

// project reads a file's project (a copy), and says whether it has one yet.
func (st *scriptStore) project(key, path string) (scriptProject, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	p := st.loadLocked(key, path)
	return *p, p.Version > 0
}

var scriptFileName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_. -]{0,78}\.(js|gs)$`)

func validFiles(files []scripting.File) error {
	if len(files) == 0 || len(files) > 40 {
		return fmt.Errorf("%w: a project has 1 to 40 files", errScriptBad)
	}
	seen := map[string]bool{}
	total := 0
	for _, f := range files {
		if !scriptFileName.MatchString(f.Name) {
			return fmt.Errorf("%w: %q is not a file name (letters, digits, dot, ending .js)", errScriptBad, f.Name)
		}
		if seen[strings.ToLower(f.Name)] {
			return fmt.Errorf("%w: two files are named %q", errScriptBad, f.Name)
		}
		seen[strings.ToLower(f.Name)] = true
		total += len(f.Code)
	}
	if total > scripting.LimitsMenu.MaxSource {
		return fmt.Errorf("%w: the project is larger than 1 MB", errScriptBad)
	}
	return nil
}

// save writes the files of a project. A new project is version 0 going in; one that exists is replaced only when version is the one the editor opened.
func (st *scriptStore) save(key, path string, version int, files []scripting.File) (scriptProject, error) {
	if err := validFiles(files); err != nil {
		return scriptProject{}, err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	p := st.loadLocked(key, path)
	if p.Version != version {
		return scriptProject{}, errScriptStale
	}
	p.Version++
	p.Files = append([]scripting.File(nil), files...)
	st.saveLocked(key, p)
	return *p, nil
}

func (st *scriptStore) setGrants(key, path string, scopes, hosts []string) error {
	for _, sc := range scopes {
		if !scripting.ValidScope(sc) {
			return fmt.Errorf("%w: %q is not a scope", errScriptBad, sc)
		}
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	p := st.loadLocked(key, path)
	if p.Version == 0 {
		return errScriptNone
	}
	p.Granted = append([]string{}, scopes...)
	has := false
	for _, sc := range scopes {
		if sc == scripting.ScopeFetch {
			has = true
		}
	}
	if has {
		p.Hosts = cleanHosts(hosts)
	} else {
		p.Hosts = []string{}
	}
	st.saveLocked(key, p)
	return nil
}

func cleanHosts(in []string) []string {
	out := []string{}
	for _, h := range in {
		h = strings.ToLower(strings.TrimSpace(h))
		h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
		if i := strings.IndexAny(h, "/:"); i >= 0 {
			h = h[:i]
		}
		if h != "" && len(h) <= 253 && len(out) < 20 {
			out = append(out, h)
		}
	}
	return out
}

func setOf(l []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range l {
		m[s] = true
	}
	return m
}

const maxKeptRuns = 50

func (st *scriptStore) recordRun(key, path, source, function string, r scripting.Result) {
	logs := r.Logs
	if logs == nil {
		logs = []scripting.Log{}
	}
	row := scriptRun{Function: function, Source: source, OK: r.Err == nil, DurationMS: int(r.Duration / time.Millisecond), Calls: r.Calls, Logs: logs, By: "You", At: time.Now().UTC()}
	if r.Err != nil {
		row.ErrorKind, row.ErrorText = r.Err.Kind, r.Err.Message
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	p := st.loadLocked(key, path)
	p.NextRun++
	row.ID = p.NextRun
	p.Runs = append([]scriptRun{row}, p.Runs...)
	if len(p.Runs) > maxKeptRuns {
		p.Runs = p.Runs[:maxKeptRuns]
	}
	if p.Version > 0 {
		st.saveLocked(key, p)
	}
}

// copyProject gives a file saved under a new name the scripts of the old one (Save as keeps the old file and its scripts as they are); an unsaved
// window's scripts move to the file's key, since the window has no other home.
func (st *scriptStore) rekey(oldKey, newKey, newPath string) {
	if oldKey == newKey {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	p, ok := st.proj[oldKey]
	if !ok {
		p = st.loadLocked(oldKey, "")
	}
	if p.Version == 0 {
		return
	}
	cp := *p
	cp.Path = newPath
	cp.Runs = nil
	cp.Triggers = append([]*scriptTrigger(nil), p.Triggers...)
	cp.KV = map[string]json.RawMessage{}
	for k, v := range p.KV {
		cp.KV[k] = v
	}
	st.proj[newKey] = &cp
	st.saveLocked(newKey, &cp)
	if strings.HasPrefix(oldKey, "new-") {
		delete(st.proj, oldKey)
		if st.dir != "" {
			_ = os.Remove(st.file(oldKey))
		}
	}
}

// ---- the script's own small store ----

const maxStoreValue = 8 << 10
const maxStoreKeys = 200

func (st *scriptStore) kvLocked(key, path, owner string) map[string]json.RawMessage {
	if strings.HasPrefix(owner, "addon:") {
		for _, a := range st.addon.Addons {
			if "addon:"+a.ID == owner {
				if a.KV == nil {
					a.KV = map[string]json.RawMessage{}
				}
				return a.KV
			}
		}
		return map[string]json.RawMessage{}
	}
	p := st.loadLocked(key, path)
	if p.KV == nil {
		p.KV = map[string]json.RawMessage{}
	}
	return p.KV
}

func (st *scriptStore) kvGet(key, path, owner, k string) any {
	st.mu.Lock()
	defer st.mu.Unlock()
	raw, ok := st.kvLocked(key, path, owner)[k]
	if !ok {
		return nil
	}
	var v any
	_ = json.Unmarshal(raw, &v)
	return v
}

func (st *scriptStore) kvSet(key, path, owner, k string, v any) error {
	b, err := json.Marshal(v)
	if err != nil || len(b) > maxStoreValue {
		return fmt.Errorf("%w: a stored value is at most 8 KB", errScriptBad)
	}
	if k == "" || len(k) > 100 {
		return fmt.Errorf("%w: a key is 1 to 100 characters", errScriptBad)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	m := st.kvLocked(key, path, owner)
	if _, has := m[k]; !has && len(m) >= maxStoreKeys {
		return fmt.Errorf("%w: a script keeps at most %d keys", errScriptBad, maxStoreKeys)
	}
	m[k] = b
	st.flushKVLocked(key, path, owner)
	return nil
}

func (st *scriptStore) kvDelete(key, path, owner, k string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.kvLocked(key, path, owner), k)
	st.flushKVLocked(key, path, owner)
}

func (st *scriptStore) kvKeys(key, path, owner string) []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	ks := []string{}
	for k := range st.kvLocked(key, path, owner) {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func (st *scriptStore) flushKVLocked(key, path, owner string) {
	if strings.HasPrefix(owner, "addon:") {
		st.saveAddonsLocked()
		return
	}
	if p := st.loadLocked(key, path); p.Version > 0 {
		st.saveLocked(key, p)
	}
}

// ---- pages a script showed ----

func (st *scriptStore) saveFrame(html string) (string, error) {
	if len(html) > 256<<10 {
		return "", fmt.Errorf("%w: a panel is at most 256 KB", errScriptBad)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	for k, f := range st.frame {
		if now.After(f.exp) {
			delete(st.frame, k)
		}
	}
	id := newID()
	st.frame[id] = frame{html, now.Add(30 * time.Minute)}
	return id, nil
}

func (st *scriptStore) getFrame(id string) (string, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	f, ok := st.frame[id]
	if !ok || time.Now().After(f.exp) {
		return "", false
	}
	return f.html, true
}
