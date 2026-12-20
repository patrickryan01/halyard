package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/patrickryan01/halyard/internal/hearthfiles"
)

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

func (s *Server) hearthRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/hearth/status", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			writeJSON(w, map[string]any{"connected": false})
			return
		}
		who, err := c.Whoami(r.Context())
		if err != nil {
			writeJSON(w, map[string]any{"connected": false, "url": c.Base, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"connected": true, "url": c.Base, "name": who.Name})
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
	h("GET /api/hearth/tree", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		sp, err := c.Spaces(ctx)
		if sp == nil {
			sp = []hearthfiles.Space{}
		}
		return sp, err
	}))
	h("GET /api/hearth/files", view(s, func(ctx context.Context, q func(string) string) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		fs, err := c.List(ctx, q("space"), q("kind"))
		if fs == nil {
			fs = []hearthfiles.File{}
		}
		return fs, err
	}))
	h("GET /api/hearth/file", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		b, err := c.Download(r.Context(), r.URL.Query().Get("id"))
		if err != nil {
			fail(w, 502, err)
			return
		}
		name := r.URL.Query().Get("name")
		if name == "" {
			name = "file.pdf"
		}
		file(w, name, "application/pdf", b)
	})
	h("POST /api/hearth/upload", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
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
		f, err := c.Upload(r.Context(), q.Get("space"), q.Get("title"), name, b)
		if err != nil {
			fail(w, 502, err)
			return
		}
		writeJSON(w, f)
	})
	h("POST /api/hearth/save", func(w http.ResponseWriter, r *http.Request) {
		c, err := s.hearth()
		if err != nil {
			fail(w, 400, err)
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<20))
		if err != nil {
			fail(w, 400, err)
			return
		}
		if err := c.Save(r.Context(), r.URL.Query().Get("id"), r.URL.Query().Get("name"), b); err != nil {
			fail(w, 502, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	h("POST /api/hearth/save-attachment", call(s, func(ctx context.Context, in struct {
		Account string `json:"account"`
		Msg     string `json:"msg"`
		Att     string `json:"att"`
		Name    string `json:"name"`
		Space   string `json:"space"`
	}) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		b, ct, err := s.Eng.Attachment(ctx, in.Account, in.Msg, in.Att)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(string(b), "%PDF-") && ct != "application/pdf" {
			return nil, errors.New("Hearth Files keeps PDFs from mail for now; save other files to your computer")
		}
		name := in.Name
		if name == "" {
			name = "attachment.pdf"
		}
		return c.Upload(ctx, in.Space, "", name, b)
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
	h("POST /api/hearth/archive", call(s, func(ctx context.Context, in idIn) (any, error) {
		c, err := s.hearth()
		if err != nil {
			return nil, err
		}
		return nil, c.Archive(ctx, in.ID)
	}))
}
