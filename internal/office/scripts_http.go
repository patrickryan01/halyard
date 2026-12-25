package office

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/patrickryan01/halyard/internal/office/scripting"
)

// The routes the script editor in the page calls, the same ones Hearth answers, for the file that is open in this window. Nothing here is shared with anybody
// else: one person, one computer, and a run is their own.

// scriptDoc finds the open sheet or document the route is about.
func (s *Server) scriptDoc(w http.ResponseWriter, r *http.Request) *Doc {
	d := s.pathDoc(w, r)
	if d == nil {
		return nil
	}
	if d.Kind != KindSheet && d.Kind != KindDoc {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "scripts run in Documents and Sheets"})
		return nil
	}
	return d
}

func scriptErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errScriptStale):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, errScriptBad):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, errScriptNone):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "the scripts could not be reached"})
	}
}

func scopeTexts() map[string]string {
	out := map[string]string{}
	for _, sc := range localScopes {
		out[sc] = scripting.ScopeText[sc]
	}
	return out
}

func (s *Server) getScripts(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	key, path := s.scripts.pathOf(d)
	out := map[string]any{"custom": s.scripts.customNames(d), "canEdit": true, "scopes": localScopes, "scopeText": scopeTexts(), "files": []scripting.File{}, "functions": []string{}, "version": 0, "granted": []string{}, "hosts": []string{}}
	if p, ok := s.scripts.st.project(key, path); ok {
		g := []string{}
		for _, sc := range localScopes {
			if setOf(p.Granted)[sc] {
				g = append(g, sc)
			}
		}
		hs := p.Hosts
		if hs == nil {
			hs = []string{}
		}
		out["files"], out["functions"], out["version"], out["granted"], out["hosts"], out["id"] = p.Files, functionsOf(p.Files), p.Version, g, hs, key
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) putScripts(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	var in struct {
		Version int              `json:"version"`
		Files   []scripting.File `json:"files"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	key, path := s.scripts.pathOf(d)
	p, err := s.scripts.st.save(key, path, in.Version, in.Files)
	if err != nil {
		scriptErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": p.Version, "functions": functionsOf(p.Files), "custom": s.scripts.customNames(d), "id": key})
}

func (s *Server) postScriptRun(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	var in struct {
		Function  string `json:"function"`
		Args      []any  `json:"args"`
		Source    string `json:"source"`
		Tab       string `json:"tab"`
		Selection string `json:"selection"`
		Addon     string `json:"addon"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil || in.Function == "" || len(in.Function) > 80 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name the function to run"})
		return
	}
	src := srcEditor
	switch in.Source {
	case srcMenu, srcDialog, srcOpen, srcEdit:
		src = in.Source
	}
	ri := runIn{Function: in.Function, Args: in.Args, Source: src, Tab: in.Tab, Selection: in.Selection, Simple: src == srcOpen || src == srcEdit}
	var out *scriptOutcome
	var err error
	if in.Addon != "" {
		ad := s.scripts.addonByID(d, in.Addon)
		if ad == nil {
			scriptErr(w, errScriptNone)
			return
		}
		out, err = s.scripts.runAddon(r.Context(), d, ad, ri)
	} else {
		out, err = s.scripts.run(r.Context(), d, ri)
	}
	if err != nil {
		scriptErr(w, err)
		return
	}
	s.frameURLs(out)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) postScriptGrants(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	var in struct {
		Scopes []string `json:"scopes"`
		Hosts  []string `json:"hosts"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	for _, sc := range in.Scopes {
		if !localScope(sc) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": sc + " is not a permission a file on this computer has"})
			return
		}
	}
	key, path := s.scripts.pathOf(d)
	if err := s.scripts.st.setGrants(key, path, in.Scopes, in.Hosts); err != nil {
		scriptErr(w, err)
		return
	}
	if in.Scopes == nil {
		in.Scopes = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"granted": in.Scopes})
}

func (s *Server) getScriptRuns(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	key, path := s.scripts.pathOf(d)
	p, _ := s.scripts.st.project(key, path)
	runs := p.Runs
	if runs == nil {
		runs = []scriptRun{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) getScriptTriggers(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	key, path := s.scripts.pathOf(d)
	p, _ := s.scripts.st.project(key, path)
	ts := p.Triggers
	if ts == nil {
		ts = []*scriptTrigger{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"triggers": ts, "me": meID})
}

func (s *Server) postScriptTrigger(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	var in scriptTrigger
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	t, err := s.scripts.addTrigger(d, in)
	if err != nil {
		scriptErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) deleteScriptTrigger(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	if err := s.scripts.removeTrigger(d, r.PathValue("tid")); err != nil {
		scriptErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
}

func (s *Server) postScriptEvent(w http.ResponseWriter, r *http.Request) {
	d := s.scriptDoc(w, r)
	if d == nil {
		return
	}
	var in struct {
		Event string         `json:"event"`
		Tab   string         `json:"tab"`
		Data  map[string]any `json:"data"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil || (in.Event != evOpen && in.Event != evEdit && in.Event != evChange) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the events are open, edit and change"})
		return
	}
	outs, menus := s.scripts.event(r.Context(), d, in.Event, in.Tab, in.Data)
	writeJSON(w, http.StatusOK, map[string]any{"ran": len(outs), "ui": menus})
}

// frameBridge is the one script every sandboxed panel gets: hearth.run asks the script to run one of its own functions and answers with what it returned,
// over postMessage to the page that opened the panel.
const frameBridge = `<script>(function(){var p={};window.hearth={run:function(fn,args){return new Promise(function(ok,no){var id=Math.random().toString(36).slice(2);p[id]=[ok,no];parent.postMessage({hs:1,id:id,fn:fn,args:args||[]},"*");});},close:function(){parent.postMessage({hs:1,close:1},"*");}};window.addEventListener("message",function(e){var d=e.data;if(!d||!d.hs||!p[d.id]){return;}var c=p[d.id];delete p[d.id];if(d.ok){c[0](d.value);}else{c[1](new Error(d.error));}});})();</script>`

func (s *Server) frameURLs(out *scriptOutcome) {
	for i, raw := range out.UI {
		var u struct {
			Type string `json:"type"`
			HTML string `json:"html"`
		}
		if json.Unmarshal(raw, &u) != nil || u.Type != "html" {
			continue
		}
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		delete(m, "html")
		fid, err := s.scripts.st.saveFrame(frameBridge + u.HTML)
		if err != nil {
			m = map[string]any{"type": "alert", "text": "That panel is too large to show."}
		} else {
			m["src"] = "/script-frame/" + fid
		}
		out.UI[i], _ = json.Marshal(m)
	}
}

// getScriptFrame serves a panel a script showed: sandboxed with no origin of its own, so it cannot read the page around it or the network; the only door
// it has is the postMessage bridge above.
func (s *Server) getScriptFrame(w http.ResponseWriter, r *http.Request) {
	html, ok := s.scripts.st.getFrame(r.PathValue("fid"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "sandbox allow-scripts allow-forms allow-modals; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8">` + html))
}

// ---- add-ons ----

func (s *Server) getAddons(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"addons": s.scripts.addons(), "admin": true, "scopeText": scopeTexts()})
}

func (s *Server) postAddon(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DocumentID  string   `json:"documentId"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		RunsIn      []string `json:"runsIn"`
		Scopes      []string `json:"scopes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	d := s.doc(in.DocumentID)
	if d == nil || (d.Kind != KindSheet && d.Kind != KindDoc) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such document"})
		return
	}
	a, err := s.scripts.publish(d, in.Name, in.Description, in.RunsIn, in.Scopes)
	if err != nil {
		scriptErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) deleteAddon(w http.ResponseWriter, r *http.Request) {
	if err := s.scripts.withdraw(r.PathValue("aid")); err != nil {
		scriptErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"withdrawn": true})
}

func (s *Server) postAddonInstall(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Scopes []string `json:"scopes"`
		Hosts  []string `json:"hosts"`
		DocID  string   `json:"docId"`
		Tab    string   `json:"tab"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	if _, err := s.scripts.install(r.PathValue("aid"), in.Scopes, in.Hosts); err != nil {
		scriptErr(w, err)
		return
	}
	menus := []json.RawMessage{}
	if d := s.doc(in.DocID); d != nil && (d.Kind == KindSheet || d.Kind == KindDoc) {
		if ad := s.scripts.addonByID(d, r.PathValue("aid")); ad != nil && setOf(functionsOf(ad.Files))["onInstall"] {
			if o, err := s.scripts.runAddon(r.Context(), d, ad, runIn{Function: "onInstall", Args: []any{map[string]any{}}, Source: "install", Tab: in.Tab, Simple: true}); err == nil {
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
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"installed": true, "ui": menus})
}

func (s *Server) deleteAddonInstall(w http.ResponseWriter, r *http.Request) {
	if err := s.scripts.uninstall(r.PathValue("aid")); err != nil {
		scriptErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
}
