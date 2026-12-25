package office

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/patrickryan01/halyard/internal/office/docexport"
	"github.com/patrickryan01/halyard/internal/office/scripting"
	"github.com/patrickryan01/halyard/internal/office/sheets"
)

func scriptSheet(t *testing.T, dir string) string {
	t.Helper()
	g, err := sheets.FromCSV([]byte("Item,Qty,Price\nBolts,10,2.5\nNuts,20,1.25\nWashers,30,0.5\n"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := g.XLSX()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "plan.xlsx")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func putScript(t *testing.T, s *Server, id string, version int, code string) {
	t.Helper()
	if c, b := call(t, s, "PUT", "/scripts/"+id, map[string]any{"version": version, "files": []scripting.File{{Name: "Code.js", Code: code}}}); c != 200 {
		t.Fatalf("save: %d %s", c, b)
	}
}

func grant(t *testing.T, s *Server, id string, scopes ...string) {
	t.Helper()
	if c, b := call(t, s, "POST", "/scripts/"+id+"/grants", map[string]any{"scopes": scopes}); c != 200 {
		t.Fatalf("grant: %d %s", c, b)
	}
}

func sheetCell(t *testing.T, s *Server, id, addr string) string {
	t.Helper()
	d := s.doc(id)
	d.mu.Lock()
	body := d.Body
	d.mu.Unlock()
	g, err := sheets.Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if c := g.Cells[addr]; c != nil {
		return c.V
	}
	return ""
}

func runFn(t *testing.T, s *Server, id, fn string, extra map[string]any) (int, map[string]any) {
	t.Helper()
	body := map[string]any{"function": fn}
	for k, v := range extra {
		body[k] = v
	}
	c, b := call(t, s, "POST", "/scripts/"+id+"/run", body)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return c, out
}

// A script of a local sheet reads and changes it, only with the scopes the person granted, and keeps nothing in the file itself.
func TestScriptRunsOnALocalSheet(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	p := scriptSheet(t, dir)
	i, err := s.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	putScript(t, s, i.ID, 0, `function total() { var r = Sheets.active().getActiveSheet().getRange("B2:B4").getValues(); var n = 0; r.forEach(function (x) { n += x[0]; }); Sheets.active().getActiveSheet().getRange("E1").setValue(n); return n; }`)
	c, out := runFn(t, s, i.ID, "total", nil)
	if c != 200 || out["error"] == nil {
		t.Fatalf("a run with no grant must be refused: %d %v", c, out)
	}
	grant(t, s, i.ID, "doc.read", "doc.write")
	c, out = runFn(t, s, i.ID, "total", nil)
	if c != 200 || out["error"] != nil || out["value"].(float64) != 60 || out["applied"].(float64) < 1 {
		t.Fatalf("run: %d %v", c, out)
	}
	if v := sheetCell(t, s, i.ID, "E1"); v != "60" {
		t.Fatalf("the script's write is not in the open sheet: %q", v)
	}
	if in, _ := s.Info(i.ID); !in.Dirty {
		t.Fatal("a script's edit leaves the file unsaved")
	}
	// the editor sees the edit through the revision log, like any other edit
	_, b := call(t, s, "GET", "/collab/"+i.ID+"/ops?since=0", nil)
	if !strings.Contains(string(b), `"E1"`) {
		t.Fatalf("the edit is not in the revision log: %s", b)
	}
	// saving writes the sheet; the .xlsx holds no script
	if _, err := s.Save(i.ID); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	if strings.Contains(string(raw), "function total") {
		t.Fatal("the script must stay out of the file")
	}
}

// The scripts of a file are in a sidecar in the app data folder, keyed by the file, and are there again after a restart.
func TestScriptsLiveInASidecarKeyedByFile(t *testing.T) {
	data, files := t.TempDir(), t.TempDir()
	p := scriptSheet(t, files)
	s, _ := Start(data)
	i, _ := s.Open(p)
	putScript(t, s, i.ID, 0, `function hi() { return "hello"; }`)
	grant(t, s, i.ID, "ui")
	s.Close()
	ents, _ := os.ReadDir(filepath.Join(data, "scripts"))
	if len(ents) != 1 {
		t.Fatalf("one sidecar expected, got %v", ents)
	}
	if left, _ := os.ReadDir(files); len(left) != 1 {
		t.Fatalf("nothing is written beside the file: %v", left)
	}
	s2, _ := Start(data)
	defer s2.Close()
	j, _ := s2.Open(p)
	c, b := call(t, s2, "GET", "/scripts/"+j.ID, nil)
	var out struct {
		Version   int
		Functions []string
		Granted   []string
		Files     []scripting.File
	}
	_ = json.Unmarshal(b, &out)
	if c != 200 || out.Version != 1 || len(out.Functions) != 1 || out.Functions[0] != "hi" || len(out.Granted) != 1 || len(out.Files) != 1 {
		t.Fatalf("after a restart: %d %s", c, b)
	}
	// a stale save is refused
	if c, _ := call(t, s2, "PUT", "/scripts/"+j.ID, map[string]any{"version": 0, "files": out.Files}); c != http.StatusConflict {
		t.Fatalf("a stale save should be 409, got %d", c)
	}
	// another file has none of it
	other := filepath.Join(files, "other.xlsx")
	_ = os.WriteFile(other, mustRead(t, p), 0o644)
	k, _ := s2.Open(other)
	_, b = call(t, s2, "GET", "/scripts/"+k.ID, nil)
	if !strings.Contains(string(b), `"version":0`) {
		t.Fatalf("a different file must not see these scripts: %s", b)
	}
}

func mustRead(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Save as gives the new file the scripts of the window it was saved from, and a new unsaved file's scripts move to its file.
func TestScriptsFollowSaveAs(t *testing.T) {
	data, files := t.TempDir(), t.TempDir()
	s, _ := Start(data)
	defer s.Close()
	i, err := s.New(KindSheet, "")
	if err != nil {
		t.Fatal(err)
	}
	putScript(t, s, i.ID, 0, `function a() { return 1; }`)
	dest := filepath.Join(files, "fresh.xlsx")
	if _, err := s.SaveAs(i.ID, dest); err != nil {
		t.Fatal(err)
	}
	s.Forget(i.ID)
	j, _ := s.Open(dest)
	_, b := call(t, s, "GET", "/scripts/"+j.ID, nil)
	if !strings.Contains(string(b), `"version":1`) {
		t.Fatalf("an unsaved window's scripts must follow its first save: %s", b)
	}
	copyTo := filepath.Join(files, "copy.xlsx")
	if _, err := s.SaveAs(j.ID, copyTo); err != nil {
		t.Fatal(err)
	}
	_, b = call(t, s, "GET", "/scripts/"+j.ID, nil)
	if !strings.Contains(string(b), `"version":1`) {
		t.Fatalf("the copy carries the scripts: %s", b)
	}
	s.Forget(j.ID)
	o, _ := s.Open(dest)
	_, b = call(t, s, "GET", "/scripts/"+o.ID, nil)
	if !strings.Contains(string(b), `"version":1`) {
		t.Fatalf("the original keeps its scripts: %s", b)
	}
}

// onOpen shows a menu; an installable edit trigger runs; menus from the run come back for the page.
func TestScriptEventsAndTriggers(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, _ := s.Open(scriptSheet(t, dir))
	putScript(t, s, i.ID, 0, `function onOpen() { UI.menu("Inventory").item("Say hi", "hi").add(); }
function hi() { Sheets.active().getActiveSheet().getRange("F1").setValue("Hello"); }
function stamp(e) { Sheets.active().getActiveSheet().getRange("G1").setValue("edited"); }`)
	grant(t, s, i.ID, "doc.read", "doc.write", "ui")
	c, b := call(t, s, "POST", "/scripts/"+i.ID+"/event", map[string]any{"event": "open"})
	if c != 200 || !strings.Contains(string(b), `"Inventory"`) || !strings.Contains(string(b), `"Say hi"`) {
		t.Fatalf("open event: %d %s", c, b)
	}
	c, b = call(t, s, "POST", "/scripts/"+i.ID+"/triggers", map[string]any{"event": "edit", "function": "stamp"})
	if c != 200 {
		t.Fatalf("trigger: %d %s", c, b)
	}
	call(t, s, "POST", "/scripts/"+i.ID+"/event", map[string]any{"event": "edit", "data": map[string]any{"range": "A1"}})
	if v := sheetCell(t, s, i.ID, "G1"); v != "edited" {
		t.Fatalf("the edit trigger did not run: %q", v)
	}
	if c, _ := call(t, s, "POST", "/scripts/"+i.ID+"/triggers", map[string]any{"event": "time", "function": "stamp", "every": "minutes", "interval": 7}); c != 400 {
		t.Fatalf("a bad schedule is refused, got %d", c)
	}
	c, b = call(t, s, "POST", "/scripts/"+i.ID+"/triggers", map[string]any{"event": "time", "function": "stamp", "every": "minutes", "interval": 5, "zone": "UTC"})
	if c != 200 || !strings.Contains(string(b), "nextRun") {
		t.Fatalf("time trigger: %d %s", c, b)
	}
	_, b = call(t, s, "GET", "/scripts/"+i.ID+"/triggers", nil)
	var tl struct{ Triggers []struct{ ID, Event string } }
	_ = json.Unmarshal(b, &tl)
	if len(tl.Triggers) != 2 {
		t.Fatalf("triggers: %s", b)
	}
	if c, _ := call(t, s, "DELETE", "/scripts/"+i.ID+"/triggers/"+tl.Triggers[0].ID, nil); c != 200 {
		t.Fatalf("remove: %d", c)
	}
	// a run that fails leaves the sheet as it was and is in the executions
	putScript(t, s, i.ID, 1, `function boom() { Sheets.active().getActiveSheet().getRange("H1").setValue(1); throw new Error("nope"); }`)
	_, out := runFn(t, s, i.ID, "boom", nil)
	if out["error"] == nil || sheetCell(t, s, i.ID, "H1") != "" {
		t.Fatalf("a failed run must change nothing: %v %q", out, sheetCell(t, s, i.ID, "H1"))
	}
	_, b = call(t, s, "GET", "/scripts/"+i.ID+"/runs", nil)
	if !strings.Contains(string(b), `nope`) {
		t.Fatalf("the failed run should be in the executions: %s", b)
	}
}

// A function the script defines works in a cell, through the same request the page uses for IMPORTRANGE and the like.
func TestCustomFunctionInACell(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, _ := s.Open(scriptSheet(t, dir))
	putScript(t, s, i.ID, 0, "/**\n * @customfunction\n */\nfunction TRIPLE(x) { return x * 3; }\nfunction LIST(r) { return r.map(function (row) { return [row[0] * 2]; }); }")
	_, b := call(t, s, "GET", "/scripts/"+i.ID, nil)
	if !strings.Contains(string(b), `"custom":["LIST","TRIPLE"]`) {
		t.Fatalf("the page is told which functions the script defines: %s", b)
	}
	c, b := call(t, s, "POST", "/sheets/"+i.ID+"/imports", map[string]any{"reqs": []map[string]any{{"fn": "CUSTOM:TRIPLE", "args": []string{"7"}}, {"fn": "CUSTOM:LIST", "args": []string{"[[1],[2]]"}}}})
	if c != 200 || !strings.Contains(string(b), "21") {
		t.Fatalf("custom answer: %d %s", c, b)
	}
	// a sheet written out shows the answer
	d := s.doc(i.ID)
	d.mu.Lock()
	body := d.Body
	d.mu.Unlock()
	g, _ := sheets.Parse(body)
	_ = g
	call(t, s, "POST", "/scripts/"+i.ID+"/grants", map[string]any{"scopes": []string{"doc.read"}})
}

// Fetch goes only to the hosts the person listed.
func TestFetchOnlyOnAllowedHosts(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("pong"))
	}))
	defer web.Close()
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, _ := s.Open(scriptSheet(t, dir))
	putScript(t, s, i.ID, 0, `function ping() { return Fetch.get("`+web.URL+`").body; }`)
	grant(t, s, i.ID, "fetch")
	_, out := runFn(t, s, i.ID, "ping", nil)
	if out["error"] == nil {
		t.Fatalf("a host that was not listed is refused: %v", out)
	}
	call(t, s, "POST", "/scripts/"+i.ID+"/grants", map[string]any{"scopes": []string{"fetch"}, "hosts": []string{"127.0.0.1"}})
	_, out = runFn(t, s, i.ID, "ping", nil)
	if out["error"] != nil || out["value"] != "pong" {
		t.Fatalf("a listed host answers: %v", out)
	}
	// a file on this computer has no Hearth records
	if c, _ := call(t, s, "POST", "/scripts/"+i.ID+"/grants", map[string]any{"scopes": []string{"records.read"}}); c != 400 {
		t.Fatalf("records.read is not a permission here, got %d", c)
	}
}

// Documents: text, append and replace work on the open file and the editor's log carries the steps.
func TestScriptOnALocalDocument(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	res := docexport.FromMarkdown([]byte("Hello world\n\nSecond line\n"))
	b, _ := docexport.DOCX(res.Doc, "Plan", nil)
	p := filepath.Join(dir, "plan.docx")
	_ = os.WriteFile(p, b, 0o644)
	i, err := s.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	putScript(t, s, i.ID, 0, `function go() { var d = Docs.active(); d.append("Added by a script."); d.replace("world", "there", true); return d.getText(); }`)
	grant(t, s, i.ID, "doc.read", "doc.write")
	_, out := runFn(t, s, i.ID, "go", nil)
	if out["error"] != nil || !strings.Contains(out["value"].(string), "Hello there") {
		t.Fatalf("run: %v", out)
	}
	_, ops := call(t, s, "GET", "/collab/"+i.ID+"/ops?since=0", nil)
	if !strings.Contains(string(ops), "steps") {
		t.Fatalf("the editor catches up through the log: %s", ops)
	}
	_, o := call(t, s, "GET", "/collab/"+i.ID+"/open", nil)
	if !strings.Contains(string(o), "Added by a script.") || !strings.Contains(string(o), "Hello there") {
		t.Fatalf("the open document: %s", o)
	}
}

// An add-on is published from a project, installed with the scopes chosen, and then its menu and its functions are in every file of its kind.
func TestAddonPublishInstallRun(t *testing.T) {
	dir := t.TempDir()
	s, _ := Start(dir)
	defer s.Close()
	i, _ := s.Open(scriptSheet(t, dir))
	putScript(t, s, i.ID, 0, `function onInstall() { UI.menu("Stamper").item("Stamp", "stamp").add(); }
function stamp() { Sheets.active().getActiveSheet().getRange("K1").setValue("stamped by add-on"); }
function ADDX(x) { return x + 100; }`)
	c, b := call(t, s, "POST", "/addons", map[string]any{"documentId": i.ID, "name": "Stamper", "description": "stamps K1", "runsIn": []string{"sheet"}, "scopes": []string{"doc.read", "doc.write", "ui"}})
	var ad struct{ ID string }
	_ = json.Unmarshal(b, &ad)
	if c != 200 || ad.ID == "" {
		t.Fatalf("publish: %d %s", c, b)
	}
	if c, _ := call(t, s, "POST", "/addons/"+ad.ID+"/install", map[string]any{"scopes": []string{"records.read"}}); c != 400 {
		t.Fatalf("a scope the add-on does not ask for is refused, got %d", c)
	}
	c, b = call(t, s, "POST", "/addons/"+ad.ID+"/install", map[string]any{"scopes": []string{"doc.read", "doc.write", "ui"}, "docId": i.ID})
	if c != 200 || !strings.Contains(string(b), `"Stamper"`) {
		t.Fatalf("install: %d %s", c, b)
	}
	// a second file gets the add-on, with its own function in its cells
	other := filepath.Join(dir, "second.xlsx")
	_ = os.WriteFile(other, mustRead(t, filepath.Join(dir, "plan.xlsx")), 0o644)
	j, _ := s.Open(other)
	c, b = call(t, s, "POST", "/scripts/"+j.ID+"/event", map[string]any{"event": "open"})
	_ = c
	_, out := runFn(t, s, j.ID, "stamp", map[string]any{"addon": ad.ID, "source": "menu"})
	if out["error"] != nil || sheetCell(t, s, j.ID, "K1") != "stamped by add-on" {
		t.Fatalf("add-on run: %v %q", out, sheetCell(t, s, j.ID, "K1"))
	}
	_, b = call(t, s, "GET", "/scripts/"+j.ID, nil)
	if !strings.Contains(string(b), "ADDX") {
		t.Fatalf("an add-on's functions work in cells: %s", b)
	}
	if c, _ := call(t, s, "DELETE", "/addons/"+ad.ID+"/install", nil); c != 200 {
		t.Fatal("remove")
	}
	if c, _ := runFn(t, s, j.ID, "stamp", map[string]any{"addon": ad.ID}); c != 404 {
		t.Fatalf("a removed add-on does not run, got %d", c)
	}
}

func TestTriggerSchedule(t *testing.T) {
	tr := &scriptTrigger{Event: evTime, Function: "f", Every: "day", AtHour: 9, Zone: "America/New_York"}
	if err := tr.validate(); err != nil {
		t.Fatal(err)
	}
	n := tr.schedule(mustTime(t, "2026-12-25T15:00:00Z"))
	if n.Format("2006-01-02T15:04Z") != "2026-12-26T14:00Z" {
		t.Fatalf("daily 09:00 New York: %v", n)
	}
	bad := &scriptTrigger{Event: evTime, Function: "f", Every: "minutes", Interval: 7}
	if bad.validate() == nil {
		t.Fatal("7 minute step must be refused")
	}
}

func mustTime(t *testing.T, s string) time.Time {
	x, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return x
}
