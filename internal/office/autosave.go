package office

import (
	"strings"
	"time"
)

// A file opened from disk saves itself to the same file a minute after its first edit, and again a minute after every change that follows.
// A new file that was never saved has no place to go, so it is listed as unsaved and closing asks where to put it. The close paths (a tab,
// the window, quit) ask the server, which knows the truth, and never the tab's own idea of whether it changed.

// DefaultAutosaveDelay is how long an edit waits before it is written to its file.
const DefaultAutosaveDelay = 60 * time.Second

// canAutosave says whether a file is saved in place by itself: it has a file, and that file is a format that is edited, not an export.
func canAutosave(d *Doc) bool {
	if d.Path == "" {
		return false
	}
	switch Ext(d.Path) {
	case "pdf", "epub":
		return false
	case "html", "htm":
		return d.Kind == KindDoc
	}
	return true
}

// armAutosave starts the timer for a changed file. d.mu must be held. An armed timer is left alone, so a long run of edits saves once a
// minute and not once per key.
func (s *Server) armAutosave(d *Doc) {
	if !d.Dirty || d.autosave != nil || !canAutosave(d) {
		return
	}
	delay := s.AutosaveDelay
	if delay <= 0 {
		delay = DefaultAutosaveDelay
	}
	d.autosave = time.AfterFunc(delay, func() { s.autosaveFire(d) })
}

func (s *Server) autosaveFire(d *Doc) {
	d.mu.Lock()
	d.autosave = nil
	id := d.ID
	d.mu.Unlock()
	if s.doc(id) != d {
		return // the document was closed
	}
	_, _ = s.Save(id)
	d.mu.Lock()
	if s.doc(id) == d {
		s.armAutosave(d) // changed again while the file was being written, or the write failed: try again
	}
	d.mu.Unlock()
}

func (d *Doc) stopAutosave() {
	d.mu.Lock()
	if d.autosave != nil {
		d.autosave.Stop()
		d.autosave = nil
	}
	d.mu.Unlock()
}

func (s *Server) openDocs() []*Doc {
	s.mu.Lock()
	defer s.mu.Unlock()
	ds := make([]*Doc, 0, len(s.docs))
	for _, d := range s.docs {
		ds = append(ds, d)
	}
	return ds
}

// Unsaved lists the files that closing would lose something from, read from the server's own state.
func (s *Server) Unsaved() []Info {
	out := []Info{}
	for _, d := range s.openDocs() {
		d.mu.Lock()
		ask := d.Dirty || (d.Path == "" && !(startTitles[strings.ToLower(strings.TrimSpace(d.Title))]))
		d.mu.Unlock()
		if ask {
			out = append(out, d.Info())
		}
	}
	return out
}

// SaveOpenFiles writes every changed file that has a place on disk, right now, and returns the files that are still unsaved: new files with
// no place, and any file whose write failed. Close, quit and an update restart call it so nothing is lost without a word.
func (s *Server) SaveOpenFiles() []Info {
	for _, d := range s.openDocs() {
		d.mu.Lock()
		dirty, can := d.Dirty, canAutosave(d)
		id := d.ID
		d.mu.Unlock()
		if dirty && can {
			_, _ = s.Save(id)
		}
	}
	return s.Unsaved()
}
