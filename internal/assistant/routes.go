package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/patrickryan01/halyard/internal/api"
	"github.com/patrickryan01/halyard/internal/engine"
)

const (
	keyConfig = "assistant"
	keySecret = "assistant:key"
)

// Settings and Secrets are the parts of the app's own settings table and secret store this uses. The key never goes in the settings table.
type Settings interface {
	Setting(k, def string) string
	SetSetting(k, v string) error
}

type Secrets interface {
	Get(id string) ([]byte, error)
	Put(id string, b []byte) error
	Delete(id string)
}

// Config is what the person chose.
type Config struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	BaseURL  string `json:"baseURL"`
	// Tools is "all" to load every tool up front; empty loads the core tools and finds the rest on demand.
	Tools string `json:"tools,omitempty"`
}

// Service is the assistant's settings and the way to reach it.
type Service struct {
	St  Settings
	Sec Secrets
	Srv *mcp.Server
	Eng *engine.Engine
}

func (s *Service) config() Config {
	var c Config
	_ = json.Unmarshal([]byte(s.St.Setting(keyConfig, "{}")), &c)
	return c
}

func (s *Service) key() string {
	b, err := s.Sec.Get(keySecret)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// model builds the client for the saved choice, or for a draft one with its own key and address.
func (s *Service) model(c Config, key string) (Model, error) {
	p, ok := ProviderByID(c.Provider)
	if !ok {
		return nil, errors.New("choose where the assistant gets its model")
	}
	if key == "" {
		key = s.key()
	}
	return NewModel(p, c.BaseURL, key, c.Model)
}

// Mount adds the assistant's routes to the web API.
func (s *Service) Mount(a *api.Server) {
	a.Mount("GET /api/assistant", func(w http.ResponseWriter, r *http.Request) {
		c := s.config()
		api.JSON(w, map[string]any{"providers": Providers, "config": c, "hasKey": s.key() != "",
			"ready": c.Model != "" && func() bool { _, err := s.model(c, ""); return err == nil }()})
	})
	a.Mount("POST /api/assistant/config", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Config
			Key      string `json:"key"`
			ClearKey bool   `json:"clearKey"`
		}
		if err := api.Decode(r, &in); err != nil {
			api.Fail(w, 400, err)
			return
		}
		if _, ok := ProviderByID(in.Provider); !ok && in.Provider != "" {
			api.Fail(w, 400, errors.New("unknown provider"))
			return
		}
		b, _ := json.Marshal(in.Config)
		if err := s.St.SetSetting(keyConfig, string(b)); err != nil {
			api.Fail(w, 500, err)
			return
		}
		if in.ClearKey {
			s.Sec.Delete(keySecret)
		} else if k := strings.TrimSpace(in.Key); k != "" {
			if err := s.Sec.Put(keySecret, []byte(k)); err != nil {
				api.Fail(w, 500, err)
				return
			}
		}
		api.JSON(w, map[string]bool{"ok": true})
	})
	// The models the chosen provider offers, read with the saved key or the one just typed, so the person picks from a list.
	a.Mount("POST /api/assistant/models", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Config
			Key string `json:"key"`
		}
		if err := api.Decode(r, &in); err != nil {
			api.Fail(w, 400, err)
			return
		}
		m, err := s.model(in.Config, strings.TrimSpace(in.Key))
		if err != nil {
			api.Fail(w, 400, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		ids, err := m.Models(ctx)
		if err != nil {
			api.Fail(w, 502, err)
			return
		}
		api.JSON(w, map[string]any{"models": ids})
	})
	a.Mount("POST /api/assistant/undo", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			OutboxID string `json:"outboxId"`
		}
		if err := api.Decode(r, &in); err != nil {
			api.Fail(w, 400, err)
			return
		}
		ok, err := s.Eng.Undo(in.OutboxID)
		if err != nil {
			api.Fail(w, 500, err)
			return
		}
		api.JSON(w, map[string]bool{"undone": ok})
	})
	// One request: the answer and each action arrive as lines of JSON while the assistant works.
	a.Mount("POST /api/assistant/chat", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			History []Turn `json:"history"`
			Prompt  string `json:"prompt"`
		}
		if err := api.Decode(r, &in); err != nil || strings.TrimSpace(in.Prompt) == "" {
			api.Fail(w, 400, errors.New("say what you want done"))
			return
		}
		m, err := s.model(s.config(), "")
		if err != nil {
			api.Fail(w, 409, err)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-store")
		fl, _ := w.(http.Flusher)
		enc := json.NewEncoder(w)
		emit := func(e Event) {
			_ = enc.Encode(e)
			if fl != nil {
				fl.Flush()
			}
		}
		if err := RunWith(r.Context(), s.Srv, m, in.History, in.Prompt, s.config().Tools == "all", emit); err != nil && r.Context().Err() == nil {
			emit(Event{Type: "error", Text: err.Error()})
		}
		emit(Event{Type: "done"})
	})
}
