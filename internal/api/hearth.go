package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/hearthfiles"
	"github.com/patrickryan01/halyard/internal/hearthproxy"
)

// hearthCall wraps the work that talks to Hearth: it first sends anything that was waiting, so the window sees the queue shrink as
// soon as Hearth is back.
func (s *Server) hearthDrain(ctx context.Context) {
	if s.Offline == nil || len(s.Offline.Pending()) == 0 {
		return
	}
	if c, err := s.hearth(); err == nil {
		s.Offline.Drain(ctx, c)
	}
}

// StartHearthSync sends queued uploads and saves every half minute until ctx ends.
func (s *Server) StartHearthSync(ctx context.Context) {
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c2, cancel := context.WithTimeout(ctx, 5*time.Minute)
				s.hearthDrain(c2)
				cancel()
			}
		}
	}()
}

// listAnswer answers a list from Hearth and keeps it; when Hearth cannot be reached it answers the last one kept and says so.
func (s *Server) listAnswer(w http.ResponseWriter, key string, v any, err error) {
	if err == nil {
		b, _ := json.Marshal(v)
		if s.Offline != nil {
			s.Offline.KeepList(key, b)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
		return
	}
	if hearthfiles.IsUnreachable(err) && s.Offline != nil {
		if b, ok := s.Offline.KeptList(key); ok {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Offline", "1")
			_, _ = w.Write(b)
			return
		}
	}
	fail(w, 400, err)
}

const hearthURLKey, hearthTokenKey = "hearth_url", "hearth:token"

// hearth is the signed-in Hearth, or an error that says how to sign in.
func (s *Server) hearth() (*hearthfiles.Client, error) {
	base := s.Eng.St.Setting(hearthURLKey, "")
	if base == "" {
		return nil, errors.New("connect Hearth first")
	}
	tok, err := s.Eng.Sec.Get(hearthTokenKey)
	if err != nil {
		return nil, errors.New("connect Hearth first")
	}
	return hearthfiles.New(base, string(tok))
}

// editorDoor is the loopback door to the signed-in Hearth's editors, opened on first use and made again when the address or token changes.
func (s *Server) editorDoor() (*hearthproxy.Door, error) {
	c, err := s.hearth()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.door != nil && s.door.Same(c.Base, c.Token) {
		return s.door, nil
	}
	if s.door != nil {
		s.door.Close()
		s.door = nil
	}
	d, err := hearthproxy.Open(c.Base, c.Token)
	if err != nil {
		return nil, err
	}
	s.door = d
	return d, nil
}

var editorPaths = map[string]string{"doc": "/write/", "sheet": "/sheets/", "deck": "/slides/"}

// historyPath is a file's version history page in Hearth, drawn in the window through the same door the editors use.
const historyPath = "/documents/%s/history"

func (s *Server) hearthRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	// The address that draws one Hearth Documents, Sheets or Slides file as an editor on its own, for the tool's tab.
	h("GET /api/hearth/editor", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		seg, ok := editorPaths[q("kind")]
		id := q("id")
		if !ok || id == "" || strings.ContainsAny(id, "/?#") {
			return nil, errors.New("that is not a Documents, Sheets or Slides file")
		}
		d, err := s.editorDoor()
		if err != nil {
			return nil, err
		}
		return map[string]string{"url": d.URL(seg + id)}, nil
	}))
	// A new Documents, Sheets or Slides file in Hearth, in the folder the person is looking at.
	h("POST /api/hearth/create", call(s, func(ctx context.Context, in struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
		Space string `json:"space"`
	}) (any, error) {
		if _, ok := editorPaths[in.Kind]; !ok {
			return nil, errors.New("that is not a Documents, Sheets or Slides file")
		}
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		return c.Create(ctx, in.Kind, in.Title, "", in.Space)
	}))
	// A file made in Hearth from the window and left with nothing in it is archived on the way out, so it does not sit in Files.
	h("POST /api/hearth/discard-empty", call(s, func(ctx context.Context, in struct {
		ID string `json:"id"`
	}) (any, error) {
		if in.ID == "" || strings.ContainsAny(in.ID, "/?#") {
			return nil, errors.New("that is not a Hearth file")
		}
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		ok, err := c.DiscardEmpty(ctx, in.ID)
		if err != nil {
			return map[string]bool{"discarded": false}, nil
		}
		return map[string]bool{"discarded": ok}, nil
	}))
	h("GET /api/hearth/status", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			writeJSON(w, map[string]any{"connected": false})
			return
		}
		s.hearthDrain(r.Context())
		who, err := c.Whoami(r.Context())
		if hearthfiles.IsUnreachable(err) {
			// signed in, but Hearth cannot be reached: the window keeps working from what it kept
			writeJSON(w, map[string]any{"connected": true, "offline": true, "url": c.Base, "name": s.Eng.St.Setting("hearth_name", ""), "queued": s.queued()})
			return
		}
		if err != nil {
			writeJSON(w, map[string]any{"connected": false, "url": c.Base, "error": err.Error()})
			return
		}
		_ = s.Eng.St.SetSetting("hearth_name", who.Name)
		writeJSON(w, map[string]any{"connected": true, "url": c.Base, "name": who.Name, "queued": s.queued()})
	})
	h("POST /api/hearth/connect", call(s, func(ctx context.Context, in struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}) (any, error) {
		c, err := hearthfiles.New(in.URL, in.Token)
		if err != nil {
			return nil, err
		}
		who, err := c.Whoami(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.Eng.Sec.Put(hearthTokenKey, []byte(c.Token)); err != nil {
			return nil, err
		}
		if err := s.Eng.St.SetSetting(hearthURLKey, c.Base); err != nil {
			return nil, err
		}
		return map[string]any{"connected": true, "url": c.Base, "name": who.Name}, nil
	}))
	h("POST /api/hearth/disconnect", call(s, func(ctx context.Context, in struct{}) (any, error) {
		s.Eng.Sec.Delete(hearthTokenKey)
		return nil, s.Eng.St.SetSetting(hearthURLKey, "")
	}))
	h("GET /api/hearth/tree", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		sp, err := c.Spaces(r.Context())
		if sp == nil {
			sp = []hearthfiles.Space{}
		}
		s.listAnswer(w, "tree", sp, err)
	})
	h("GET /api/hearth/files", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		q := r.URL.Query()
		fs, err := c.List(r.Context(), q.Get("space"), q.Get("kind"))
		if fs == nil {
			fs = []hearthfiles.File{}
		}
		s.listAnswer(w, "files-"+q.Get("space")+"-"+q.Get("kind"), fs, err)
	})
	h("GET /api/hearth/attached", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		fs, err := c.ListAttached(r.Context())
		if fs == nil {
			fs = []hearthfiles.Attached{}
		}
		s.listAnswer(w, "attached", fs, err)
	})
	h("GET /api/hearth/attachment", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		q := r.URL.Query()
		b, ct, err := c.Attachment(r.Context(), q.Get("doc"), q.Get("id"))
		if err != nil {
			fail(w, 502, err)
			return
		}
		name := q.Get("name")
		if name == "" {
			name = "file"
		}
		if ct == "" {
			ct = "application/octet-stream"
		}
		file(w, name, ct, b)
	})
	h("GET /api/hearth/file", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		id := r.URL.Query().Get("id")
		b, err := c.Download(r.Context(), id)
		switch {
		case err == nil:
			if s.Offline != nil {
				s.Offline.KeepFile(id, b)
			}
		case hearthfiles.IsUnreachable(err) && s.Offline != nil:
			kept, ok := s.Offline.KeptFile(id)
			if !ok {
				fail(w, 502, errors.New("Hearth is not reachable and this file has not been opened here before"))
				return
			}
			b = kept
			w.Header().Set("X-Offline", "1")
		default:
			fail(w, 502, err)
			return
		}
		name := r.URL.Query().Get("name")
		if name == "" {
			name = "file.pdf"
		}
		file(w, name, "application/pdf", b)
	})
	// send is how an upload or a save goes: straight to Hearth, or, when Hearth cannot be reached, into the queue to go when it is back.
	send := func(w http.ResponseWriter, ctx context.Context, it hearthfiles.Item, data []byte) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		switch it.Op {
		case "upload":
			var f hearthfiles.File
			if f, err = c.Upload(ctx, it.Space, it.Title, it.Name, data); err == nil {
				writeJSON(w, f)
				return
			}
		case "save":
			if err = c.Save(ctx, it.FileID, it.Name, data); err == nil {
				if s.Offline != nil {
					s.Offline.KeepFile(it.FileID, data)
				}
				writeJSON(w, map[string]bool{"ok": true})
				return
			}
		}
		if hearthfiles.IsUnreachable(err) && s.Offline != nil {
			if _, qerr := s.Offline.Enqueue(it, data); qerr == nil {
				if it.Op == "save" {
					s.Offline.KeepFile(it.FileID, data)
				}
				writeJSON(w, map[string]any{"queued": true, "waiting": s.queued()})
				return
			}
		}
		fail(w, 502, err)
	}
	h("POST /api/hearth/upload", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<20))
		if err != nil {
			fail(w, 400, err)
			return
		}
		name := q.Get("name")
		if name == "" {
			name = "file.pdf"
		}
		s.hearthDrain(r.Context())
		send(w, r.Context(), hearthfiles.Item{Op: "upload", Space: q.Get("space"), Title: q.Get("title"), Name: name}, b)
	})
	h("POST /api/hearth/save", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<20))
		if err != nil {
			fail(w, 400, err)
			return
		}
		s.hearthDrain(r.Context())
		send(w, r.Context(), hearthfiles.Item{Op: "save", FileID: q.Get("id"), Name: q.Get("name")}, b)
	})
	h("POST /api/hearth/save-attachment", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Account string `json:"account"`
			Msg     string `json:"msg"`
			Att     string `json:"att"`
			Name    string `json:"name"`
			Space   string `json:"space"`
		}
		if err := decodeBody(r, &in); err != nil {
			fail(w, 400, err)
			return
		}
		b, ct, err := s.Eng.Attachment(r.Context(), in.Account, in.Msg, in.Att)
		if err != nil {
			fail(w, 502, err)
			return
		}
		if !strings.HasPrefix(string(b), "%PDF-") && ct != "application/pdf" {
			fail(w, 400, errors.New("Hearth Files keeps PDFs from mail for now; save other files to your computer"))
			return
		}
		name := in.Name
		if name == "" {
			name = "attachment.pdf"
		}
		send(w, r.Context(), hearthfiles.Item{Op: "upload", Space: in.Space, Name: name}, b)
	})
	h("GET /api/hearth/queue", func(w http.ResponseWriter, r *http.Request) {
		if s.Offline == nil {
			writeJSON(w, []hearthfiles.Item{})
			return
		}
		writeJSON(w, s.Offline.Pending())
	})
	h("POST /api/hearth/queue/discard", call(s, func(ctx context.Context, in idIn) (any, error) {
		if s.Offline != nil {
			s.Offline.Discard(in.ID)
		}
		return nil, nil
	}))
	h("POST /api/hearth/move", call(s, func(ctx context.Context, in struct {
		ID    string `json:"id"`
		Space string `json:"space"`
	}) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		return nil, c.Move(ctx, in.ID, in.Space)
	}))
	h("POST /api/hearth/rename", call(s, func(ctx context.Context, in struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		return nil, c.Rename(ctx, in.ID, in.Title)
	}))
	// The right-click menu of a file in Files: what this person may do with it, and the people and folders its panels offer.
	h("GET /api/hearth/menu", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		return c.Menu(ctx, q("id"))
	}))
	h("POST /api/hearth/share", call(s, func(ctx context.Context, in struct {
		ID     string `json:"id"`
		Person string `json:"person"`
		Level  string `json:"level"`
		Until  string `json:"until"`
	}) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		return nil, c.Share(ctx, in.ID, in.Person, in.Level, in.Until)
	}))
	h("POST /api/hearth/unshare", call(s, func(ctx context.Context, in struct {
		ID     string `json:"id"`
		Person string `json:"person"`
	}) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		return nil, c.Unshare(ctx, in.ID, in.Person)
	}))
	// A Documents, Sheets or Slides file as a PDF, made by Hearth, to open in the PDF tool.
	h("GET /api/hearth/pdf", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		q := r.URL.Query()
		b, err := c.ExportPDF(r.Context(), q.Get("kind"), q.Get("id"))
		if err != nil {
			fail(w, 502, err)
			return
		}
		name := q.Get("name")
		if name == "" {
			name = "file.pdf"
		}
		file(w, name, "application/pdf", b)
	})
	// A file's version history page, as an address for the window to draw.
	h("GET /api/hearth/history", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		id := q("id")
		if id == "" || strings.ContainsAny(id, "/?#") {
			return nil, errors.New("that is not a Hearth file")
		}
		d, err := s.editorDoor()
		if err != nil {
			return nil, err
		}
		return map[string]string{"url": d.URL(fmt.Sprintf(historyPath, id))}, nil
	}))
	h("POST /api/hearth/archive", call(s, func(ctx context.Context, in idIn) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		return nil, c.Archive(ctx, in.ID)
	}))
}

func (s *Server) queued() int {
	if s.Offline == nil {
		return 0
	}
	return len(s.Offline.Pending())
}
