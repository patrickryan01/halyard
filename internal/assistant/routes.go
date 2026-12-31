package assistant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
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

	mu      sync.Mutex
	pending map[string]chan bool
	runs    map[string]*run
}

// ask puts a yes or no question to the person in the panel and waits for the answer, ten minutes at most. No answer is a no.
func (s *Service) ask(ctx context.Context, runID string) func(callID, line string, emit func(Event)) bool {
	return func(callID, line string, emit func(Event)) bool {
		key := runID + ":" + callID
		ch := make(chan bool, 1)
		s.mu.Lock()
		if s.pending == nil {
			s.pending = map[string]chan bool{}
		}
		s.pending[key] = ch
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.pending, key)
			s.mu.Unlock()
		}()
		emit(Event{Type: "confirm", ID: key, Text: line})
		select {
		case ok := <-ch:
			return ok
		case <-ctx.Done():
			return false
		case <-time.After(10 * time.Minute):
			return false
		}
	}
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
	a.Mount("POST /api/assistant/answer", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
			OK bool   `json:"ok"`
		}
		if err := api.Decode(r, &in); err != nil {
			api.Fail(w, 400, err)
			return
		}
		s.mu.Lock()
		ch := s.pending[in.ID]
		s.mu.Unlock()
		if ch == nil {
			api.Fail(w, 404, errors.New("that question is no longer waiting"))
			return
		}
		select {
		case ch <- in.OK:
		default:
		}
		api.JSON(w, map[string]bool{"ok": true})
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
	// A request is a run: it starts here and the window follows it with the events route. The window of the app reaches the core through an
	// in-process door that holds a response until the handler is done, so a stream cannot carry a question to the person while the run waits
	// for the answer; short polls can.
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
		id := newRunID()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		rn := &run{cancel: cancel}
		rn.cond = sync.NewCond(&rn.mu)
		s.mu.Lock()
		if s.runs == nil {
			s.runs = map[string]*run{}
		}
		s.runs[id] = rn
		s.mu.Unlock()
		go func() {
			defer cancel()
			emit := func(e Event) {
				rn.mu.Lock()
				rn.events = append(rn.events, e)
				rn.mu.Unlock()
				rn.cond.Broadcast()
			}
			if err := RunOpts(ctx, s.Srv, m, in.History, in.Prompt, Options{AllTools: s.config().Tools == "all", Ask: s.ask(ctx, id)}, emit); err != nil && ctx.Err() == nil {
				emit(Event{Type: "error", Text: err.Error()})
			}
			emit(Event{Type: "done"})
			rn.mu.Lock()
			rn.done = true
			rn.mu.Unlock()
			rn.cond.Broadcast()
			time.AfterFunc(5*time.Minute, func() {
				s.mu.Lock()
				delete(s.runs, id)
				s.mu.Unlock()
			})
		}()
		api.JSON(w, map[string]string{"id": id})
	})
	// The events of a run after the ones the window already has. It answers as soon as there is one, or after twenty seconds with none.
	a.Mount("GET /api/assistant/events", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		rn := s.runs[r.URL.Query().Get("id")]
		s.mu.Unlock()
		if rn == nil {
			api.Fail(w, 404, errors.New("that request is not running"))
			return
		}
		since, _ := strconv.Atoi(r.URL.Query().Get("since"))
		deadline := time.Now().Add(20 * time.Second)
		timer := time.AfterFunc(20*time.Second, rn.cond.Broadcast)
		defer timer.Stop()
		rn.mu.Lock()
		for len(rn.events) <= since && !rn.done && time.Now().Before(deadline) && r.Context().Err() == nil {
			rn.cond.Wait()
		}
		out := []Event{}
		if since < len(rn.events) {
			out = append(out, rn.events[since:]...)
		}
		next, done := len(rn.events), rn.done
		rn.mu.Unlock()
		api.JSON(w, map[string]any{"events": out, "next": next, "done": done})
	})
	a.Mount("POST /api/assistant/stop", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if err := api.Decode(r, &in); err != nil {
			api.Fail(w, 400, err)
			return
		}
		s.mu.Lock()
		rn := s.runs[in.ID]
		s.mu.Unlock()
		if rn != nil {
			rn.cancel()
		}
		api.JSON(w, map[string]bool{"ok": true})
	})
}

// run is one request the assistant is working on, with the events the window has not yet read.
type run struct {
	mu     sync.Mutex
	cond   *sync.Cond
	events []Event
	done   bool
	cancel context.CancelFunc
}

func newRunID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
