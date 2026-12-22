package office

import "strings"

// A new file made in the window lives in memory until the person saves it, so an empty one never reaches the disk by itself: closing it,
// going back, quitting and opening something else all leave no file behind. What is left to decide is whether the window should keep
// a tab for it. A new file with nothing in it, never saved and never named is not worth a tab or a question about saving changes, so
// the window drops it (the same rule Hearth applies to a file made there and left empty).

// startTitles are the names a new file starts with.
var startTitles = map[string]bool{"": true, "untitled": true, "untitled document": true, "untitled sheet": true, "untitled presentation": true}

// Blank says whether a new file is still as it was made: it has no place on disk, nothing in it differs from what it started with
// (typing and then deleting it again counts as nothing) and it has kept its starting name. Anything else counts as content.
func (d *Doc) Blank() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.Path == "" && !d.Dirty && startTitles[strings.ToLower(strings.TrimSpace(d.Title))]
}

// DropIfBlank closes a new file that is still blank and says whether it did. A file with a place on disk, with changes or with a name
// of the person's own is left open: it is theirs, and closing it asks as it always did. Nothing is ever written.
func (s *Server) DropIfBlank(id string) bool {
	d := s.doc(id)
	if d == nil || !d.Blank() {
		return false
	}
	s.Forget(id)
	return true
}
