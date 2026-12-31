package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/localfs"
)

// Files on this computer. The person adds folders, Halyard shows and changes what is inside them and nothing else. Every path is a folder id
// plus a path inside it, checked by internal/localfs. These routes sit behind the same guard as the rest of the API: in the native window
// there is no port at all, and in the daemon a request needs the token and a loopback Host, so no web page and no other program can reach them.

const rootsKey = "files_roots"

func (s *Server) fileRoots() []localfs.Root {
	var rs []localfs.Root
	_ = json.Unmarshal([]byte(s.Eng.St.Setting(rootsKey, "[]")), &rs)
	return rs
}

func (s *Server) saveRoots(rs []localfs.Root) error {
	b, _ := json.Marshal(rs)
	return s.Eng.St.SetSetting(rootsKey, string(b))
}

func (s *Server) localFS() *localfs.FS { return &localfs.FS{Roots: s.fileRoots} }

// suggestions are the folders a person usually wants; adding one is still the person's click, and the server, not the caller, names the path.
func suggestions() []localfs.Root {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	out := []localfs.Root{{ID: "home", Name: "Home", Path: home}}
	for _, n := range []string{"Documents", "Downloads", "Desktop", "Pictures"} {
		p := filepath.Join(home, n)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			out = append(out, localfs.Root{ID: strings.ToLower(n), Name: n, Path: p})
		}
	}
	return out
}

func newRootID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func contentType(name string) string {
	if t := mime.TypeByExtension(strings.ToLower(path.Ext(name))); t != "" {
		return t
	}
	return "application/octet-stream"
}

type pathIn struct {
	Root string `json:"root"`
	Path string `json:"path"`
	Name string `json:"name"`
	Dest string `json:"dest"`
}

func (s *Server) localFileRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/files/roots", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		rs := s.fileRoots()
		if rs == nil {
			rs = []localfs.Root{}
		}
		var sug []map[string]string
		have := map[string]bool{}
		for _, r := range rs {
			have[r.Path] = true
		}
		for _, x := range suggestions() {
			if !have[x.Path] {
				sug = append(sug, map[string]string{"id": x.ID, "name": x.Name})
			}
		}
		return map[string]any{"roots": rs, "suggestions": sug, "canPick": s.PickFolder != nil, "hearth": s.hearthConnected(), "canOpen": s.Office != nil}, nil
	}))
	h("POST /api/files/roots/add", call(s, func(ctx context.Context, in struct{ Suggestion, Path string }) (any, error) {
		var r localfs.Root
		switch {
		case in.Suggestion != "":
			for _, x := range suggestions() {
				if x.ID == in.Suggestion {
					r = x
				}
			}
			if r.Path == "" {
				return nil, errors.New("That folder is not here.")
			}
		case s.PickFolder != nil:
			p, err := s.PickFolder()
			if err != nil {
				return nil, err
			}
			if p == "" {
				return map[string]bool{"cancelled": true}, nil
			}
			r = localfs.Root{Path: p}
		case s.Token != "":
			// the background service has no folder window; the caller holds the token, so a typed path is theirs to give
			r = localfs.Root{Path: in.Path}
		default:
			return nil, errors.New("This window cannot choose a folder.")
		}
		abs, err := filepath.Abs(r.Path)
		if err != nil {
			return nil, err
		}
		if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
			return nil, errors.New("That is not a folder Halyard can open.")
		}
		r.Path = abs
		if r.Name == "" || r.ID == "" || strings.Contains(r.ID, "/") {
			r.Name = filepath.Base(abs)
			if r.Name == "." || r.Name == string(filepath.Separator) {
				r.Name = abs
			}
		}
		rs := s.fileRoots()
		for _, x := range rs {
			if x.Path == abs {
				return x, nil
			}
		}
		r.ID = newRootID()
		rs = append(rs, r)
		return r, s.saveRoots(rs)
	}))
	// Taking a folder off the list forgets it. Nothing inside it is touched.
	h("POST /api/files/roots/remove", call(s, func(ctx context.Context, in struct{ ID string }) (any, error) {
		var keep []localfs.Root
		for _, r := range s.fileRoots() {
			if r.ID != in.ID {
				keep = append(keep, r)
			}
		}
		return map[string]bool{"ok": true}, s.saveRoots(keep)
	}))
	h("GET /api/files/list", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		es, err := s.localFS().List(q("root"), q("path"))
		if err != nil {
			return nil, err
		}
		return es, nil
	}))
	h("GET /api/files/search", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		c, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		hits, err := s.localFS().Search(c, q("root"), q("path"), q("q"), 200)
		if hits == nil {
			hits = []localfs.Hit{}
		}
		return hits, err
	}))
	h("GET /api/files/read", func(w http.ResponseWriter, r *http.Request) {
		b, fi, err := s.localFS().Read(r.URL.Query().Get("root"), r.URL.Query().Get("path"))
		if err != nil {
			fail(w, 400, err)
			return
		}
		w.Header().Set("Content-Type", contentType(fi.Name()))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(b)
	})
	// Save back in place: the new bytes replace the same file, whole or not at all.
	h("POST /api/files/write", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(io.LimitReader(r.Body, localfs.MaxRead+1))
		if err != nil || int64(len(b)) > localfs.MaxRead {
			fail(w, 400, errors.New("That is too large to save here."))
			return
		}
		if err := s.localFS().Write(r.URL.Query().Get("root"), r.URL.Query().Get("path"), b); err != nil {
			fail(w, 400, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	h("POST /api/files/mkdir", call(s, func(ctx context.Context, in pathIn) (any, error) {
		p, err := s.localFS().Mkdir(in.Root, in.Path, in.Name)
		return map[string]string{"path": p}, err
	}))
	h("POST /api/files/rename", call(s, func(ctx context.Context, in pathIn) (any, error) {
		p, err := s.localFS().Rename(in.Root, in.Path, in.Name)
		return map[string]string{"path": p}, err
	}))
	h("POST /api/files/move", call(s, func(ctx context.Context, in pathIn) (any, error) {
		p, err := s.localFS().Move(in.Root, in.Path, in.Dest)
		return map[string]string{"path": p}, err
	}))
	h("POST /api/files/trash", call(s, func(ctx context.Context, in pathIn) (any, error) {
		return map[string]bool{"ok": true}, s.localFS().Trash(in.Root, in.Path)
	}))
	// Open a document in Halyard's own editors: the editors work on a path, so the path is first proved to be a file inside the folder.
	h("POST /api/files/open", call(s, func(ctx context.Context, in pathIn) (any, error) {
		if s.Office == nil {
			return nil, errors.New("This window cannot open files from this computer.")
		}
		abs, err := s.localFS().Abs(in.Root, in.Path)
		if err != nil {
			return nil, err
		}
		return s.Office.OpenPath(abs)
	}))
	h("POST /api/files/to-hearth", call(s, func(ctx context.Context, in pathIn) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, errors.New("Connect Hearth first to copy files there.")
		}
		b, fi, err := s.localFS().Read(in.Root, in.Path)
		if err != nil {
			return nil, err
		}
		f, err := c.Upload(ctx, in.Dest, strings.TrimSuffix(fi.Name(), path.Ext(fi.Name())), fi.Name(), b)
		if err != nil {
			return nil, err
		}
		return f, nil
	}))
	h("POST /api/files/from-hearth", call(s, func(ctx context.Context, in struct {
		ID, Kind, Title, Root, Path string
	}) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, errors.New("Connect Hearth first to copy files from there.")
		}
		// a PDF comes as it is; a Hearth document, sheet or slide comes as a PDF copy
		b, err := c.ExportPDF(ctx, in.Kind, in.ID)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSpace(strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(in.Title))
		if name == "" {
			name = "Hearth file"
		}
		if !strings.EqualFold(path.Ext(name), ".pdf") {
			name += ".pdf"
		}
		p, err := s.localFS().Create(in.Root, in.Path, name, b)
		return map[string]string{"path": p, "name": name}, err
	}))
}
