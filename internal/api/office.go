package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// OfficeHost is Documents, Sheets and Slides on files that live on this computer (internal/office). The desktop window provides it; the
// phone apps and the headless daemon leave it nil, and the routes then say the window has no local files.
type OfficeHost interface {
	// OpenDialog shows the computer's open window and opens what is chosen. It returns nil when the window was closed with no choice.
	OpenDialog(kind string) (any, error)
	// OpenPath opens a file by its path (a file given to the program, or dropped on it).
	OpenPath(path string) (any, error)
	// New makes a blank file that has no place on disk yet.
	New(kind, title string) (any, error)
	// URL is a fresh address that draws one open file as an editor.
	URL(id string) (string, error)
	// List is every open file.
	List(kind string) any
	// Close ends an open file in the window, leaving its file as it is.
	Close(id string)
	// DropIfBlank closes a new file that has nothing in it, was never saved and kept its starting name, and says whether it did.
	DropIfBlank(id string) bool
	// Save writes one open file to its place on disk, asking where first when it has none. cancelled is true when the person closed that window.
	Save(id string) (info any, cancelled bool, err error)
	// Unsaved writes every changed file that has a place on disk and lists the files still unsaved (new ones with no place, failed writes).
	Unsaved() any
	// Quit ends the program after the person chose what to do about unsaved files.
	Quit()
}

func (s *Server) officeRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	host := func() (OfficeHost, error) {
		if s.Office == nil {
			return nil, errors.New("this window cannot open files from this computer")
		}
		return s.Office, nil
	}
	h("GET /api/office/list", func(w http.ResponseWriter, r *http.Request) {
		o, err := host()
		if err != nil {
			writeJSON(w, []any{})
			return
		}
		writeJSON(w, o.List(r.URL.Query().Get("kind")))
	})
	h("POST /api/office/open", call(s, func(ctx context.Context, in struct {
		Kind string `json:"kind"`
		Path string `json:"path"`
	}) (any, error) {
		o, err := host()
		if err != nil {
			return nil, err
		}
		var out any
		if strings.TrimSpace(in.Path) != "" {
			out, err = o.OpenPath(in.Path)
		} else {
			out, err = o.OpenDialog(in.Kind)
		}
		if err != nil {
			return nil, err
		}
		if out == nil {
			return map[string]bool{"cancelled": true}, nil
		}
		return out, nil
	}))
	h("POST /api/office/new", call(s, func(ctx context.Context, in struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
	}) (any, error) {
		o, err := host()
		if err != nil {
			return nil, err
		}
		return o.New(in.Kind, in.Title)
	}))
	h("GET /api/office/url", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		o, err := host()
		if err != nil {
			return nil, err
		}
		u, err := o.URL(q("id"))
		if err != nil {
			return nil, err
		}
		return map[string]string{"url": u}, nil
	}))
	h("POST /api/office/close", call(s, func(ctx context.Context, in struct {
		ID string `json:"id"`
	}) (any, error) {
		o, err := host()
		if err != nil {
			return nil, err
		}
		o.Close(in.ID)
		return nil, nil
	}))
	h("POST /api/office/discard-blank", call(s, func(ctx context.Context, in struct {
		ID string `json:"id"`
	}) (any, error) {
		o, err := host()
		if err != nil {
			return nil, err
		}
		return map[string]bool{"dropped": o.DropIfBlank(in.ID)}, nil
	}))
	h("POST /api/office/save", call(s, func(ctx context.Context, in struct {
		ID string `json:"id"`
	}) (any, error) {
		o, err := host()
		if err != nil {
			return nil, err
		}
		info, cancelled, err := o.Save(in.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"info": info, "cancelled": cancelled}, nil
	}))
	h("POST /api/office/unsaved", call(s, func(ctx context.Context, in struct{}) (any, error) {
		o, err := host()
		if err != nil {
			return []any{}, nil
		}
		return o.Unsaved(), nil
	}))
	h("POST /api/office/quit", call(s, func(ctx context.Context, in struct{}) (any, error) {
		o, err := host()
		if err != nil {
			return nil, err
		}
		o.Quit()
		return nil, nil
	}))
}
