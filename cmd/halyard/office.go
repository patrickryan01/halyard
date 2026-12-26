package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/patrickryan01/halyard/internal/office"
)

// officeHost is Documents on files on this computer, for the window: the editors come from internal/office and the open and save
// windows are the computer's own, shown through the app's runtime.
type officeHost struct {
	srv *office.Server
	ctx func() context.Context
	// quitting is set once the person has answered the question about unsaved files, so closing the window then ends the program.
	quitting bool
}

func newOfficeHost(dir string, ctx func() context.Context) (*officeHost, error) {
	s, err := office.Start(dir)
	if err != nil {
		return nil, err
	}
	h := &officeHost{srv: s, ctx: ctx}
	s.Dialogs = dialogs{ctx}
	s.Debug = os.Getenv("HALYARD_OFFICE_LOG")
	return h, nil
}

func filters(fs []office.Filter) []runtime.FileFilter {
	out := make([]runtime.FileFilter, 0, len(fs))
	for _, f := range fs {
		out = append(out, runtime.FileFilter{DisplayName: f.Name, Pattern: f.Pattern})
	}
	return out
}

// dialogs are the computer's own open and save windows (office.Dialogs).
type dialogs struct{ ctx func() context.Context }

func (d dialogs) Open(title string, fs []office.Filter) (string, error) {
	c := d.ctx()
	if c == nil {
		return "", errors.New("the window is not ready yet")
	}
	return runtime.OpenFileDialog(c, runtime.OpenDialogOptions{Title: title, Filters: filters(fs)})
}

func (d dialogs) Save(title, name string, fs []office.Filter) (string, error) {
	c := d.ctx()
	if c == nil {
		return "", errors.New("the window is not ready yet")
	}
	return runtime.SaveFileDialog(c, runtime.SaveDialogOptions{Title: title, DefaultFilename: name, Filters: filters(fs), CanCreateDirectories: true})
}

// the api.OfficeHost side

func (h *officeHost) OpenDialog(kind string) (any, error) {
	p, err := dialogs{h.ctx}.Open("Open a document", office.Filters(kind))
	if err != nil || p == "" {
		return nil, err
	}
	return h.OpenPath(p)
}

func (h *officeHost) OpenPath(p string) (any, error) {
	i, err := h.srv.Open(p)
	if err != nil {
		return nil, err
	}
	return h.withURL(i)
}

func (h *officeHost) New(kind, title string) (any, error) {
	i, err := h.srv.New(kind, title)
	if err != nil {
		return nil, err
	}
	return h.withURL(i)
}

func (h *officeHost) withURL(i office.Info) (any, error) {
	u, err := h.srv.URL(i.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": i.ID, "kind": i.Kind, "title": i.Title, "path": i.Path, "dirty": i.Dirty, "url": u}, nil
}

func (h *officeHost) Save(id string) (any, bool, error) {
	i, cancelled, err := h.srv.SaveOrAsk(id)
	if err != nil || cancelled {
		return nil, cancelled, err
	}
	return i, false, nil
}

// anyDirty saves every changed file that has a place on disk and reports whether anything is still unsaved (a new file with no place, or a
// file that could not be written). The server's own state decides, never a tab's flag.
func (h *officeHost) anyDirty() bool { return len(h.srv.SaveOpenFiles()) > 0 }

// Unsaved saves what has a place on disk and lists what is still unsaved, for the window to ask about.
func (h *officeHost) Unsaved() any { return h.srv.SaveOpenFiles() }

// Shutdown is the last chance, whatever closed the program (the tray, a signal, an update): changed files with a place are written.
func (h *officeHost) Shutdown() { h.srv.SaveOpenFiles() }

// Quit ends the program for good: the window has already asked what to do about unsaved files.
func (h *officeHost) Quit() {
	h.quitting = true
	if c := h.ctx(); c != nil {
		runtime.Quit(c)
	}
}

func (h *officeHost) DropIfBlank(id string) bool    { return h.srv.DropIfBlank(id) }
func (h *officeHost) URL(id string) (string, error) { return h.srv.URL(id) }
func (h *officeHost) Close(id string)               { h.srv.Forget(id) }
func (h *officeHost) List(kind string) any {
	out := []office.Info{}
	for _, i := range h.srv.List() {
		if kind == "" || i.Kind == kind {
			out = append(out, i)
		}
	}
	return out
}

// fileArgs are the command line words that name a file this window can open as a document: what a double click in a file manager passes.
func fileArgs(args []string) []string {
	var out []string
	for _, a := range args {
		// a file manager may hand the file as an address
		if strings.HasPrefix(strings.ToLower(a), "file://") {
			if u, err := url.Parse(a); err == nil && u.Path != "" {
				a = u.Path
			}
		}
		if strings.HasPrefix(a, "-") || strings.HasPrefix(strings.ToLower(a), "mailto:") {
			continue
		}
		if st, err := os.Stat(a); err == nil && !st.IsDir() {
			if k := office.KindOf(office.Ext(a)); k != "" {
				abs, _ := filepath.Abs(a)
				out = append(out, abs)
			}
		}
	}
	return out
}
