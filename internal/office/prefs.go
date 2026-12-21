package office

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// prefs are the person's own things the editors keep beside a document: the words they added to the spelling dictionary and the
// building blocks they saved. Hearth keeps them in its database; here they are one small file in the app's data folder.
type prefs struct {
	mu     sync.Mutex
	path   string
	Words  []string     `json:"words"`
	Blocks []prefsBlock `json:"blocks"`
}

type prefsBlock struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Content json.RawMessage `json:"content"`
}

func loadPrefs(dir string) *prefs {
	p := &prefs{}
	if dir == "" {
		return p
	}
	p.path = filepath.Join(dir, "office-prefs.json")
	if b, err := os.ReadFile(p.path); err == nil {
		_ = json.Unmarshal(b, p)
	}
	return p
}

func (p *prefs) saveLocked() {
	if p.path == "" {
		return
	}
	b, _ := json.Marshal(p)
	_ = writeFile(p.path, b)
}

func (s *Server) getDictionary(w http.ResponseWriter, r *http.Request) {
	s.prefs.mu.Lock()
	words := append([]string{}, s.prefs.Words...)
	s.prefs.mu.Unlock()
	writeJSON(w, 200, map[string]any{"words": words})
}

func (s *Server) postDictionary(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Word   string `json:"word"`
		Remove bool   `json:"remove"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil {
		writeJSON(w, 400, map[string]string{"error": "malformed word"})
		return
	}
	word := strings.TrimSpace(b.Word)
	if word == "" || len(word) > 64 || strings.ContainsAny(word, " \t\r\n") {
		writeJSON(w, 400, map[string]string{"error": "a dictionary word is one word"})
		return
	}
	s.prefs.mu.Lock()
	var out []string
	for _, x := range s.prefs.Words {
		if !strings.EqualFold(x, word) {
			out = append(out, x)
		}
	}
	if !b.Remove {
		out = append(out, word)
	}
	sort.Strings(out)
	s.prefs.Words = out
	s.prefs.saveLocked()
	s.prefs.mu.Unlock()
	s.getDictionary(w, r)
}

func (s *Server) getBlocks(w http.ResponseWriter, r *http.Request) {
	s.prefs.mu.Lock()
	list := append([]prefsBlock{}, s.prefs.Blocks...)
	s.prefs.mu.Unlock()
	writeJSON(w, 200, map[string]any{"blocks": list})
}

func (s *Server) postBlock(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name    string          `json:"name"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&b); err != nil || strings.TrimSpace(b.Name) == "" || len(b.Content) == 0 {
		writeJSON(w, 400, map[string]string{"error": "a building block needs a name and some content"})
		return
	}
	id := newID()
	s.prefs.mu.Lock()
	s.prefs.Blocks = append(s.prefs.Blocks, prefsBlock{ID: id, Name: strings.TrimSpace(b.Name), Content: b.Content})
	s.prefs.saveLocked()
	s.prefs.mu.Unlock()
	writeJSON(w, 200, map[string]string{"id": id})
}

func (s *Server) removeBlock(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.prefs.mu.Lock()
	var out []prefsBlock
	for _, b := range s.prefs.Blocks {
		if b.ID != id {
			out = append(out, b)
		}
	}
	s.prefs.Blocks = out
	s.prefs.saveLocked()
	s.prefs.mu.Unlock()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
