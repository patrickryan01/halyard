// Package connections is the list of programs that are connected to Halyard's MCP server. Each connection has its own key, so one can be
// taken away without touching the others, and the page can say which one was used last and which one sent a message. The key a person
// first had (mcp-token and mcp.json) keeps working as the "Original" connection.
package connections

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/patrickryan01/halyard/internal/engine"
)

// Settings is the part of the store the manager uses.
type Settings interface {
	Setting(k, def string) string
	SetSetting(k, v string) error
}

const (
	keyList     = "connections"
	keyActivity = "connection_activity"
	// OriginalID names the key every install has had since the MCP server first shipped.
	OriginalID = "original"
	maxLog     = 200
)

type record struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Program  string `json:"program"`
	Hash     string `json:"hash"`
	Created  int64  `json:"created"`
	LastUsed int64  `json:"lastUsed"`
	Calls    int    `json:"calls"`
}

type doc struct {
	Items    []record `json:"items"`
	Original record   `json:"original"`
}

// Conn is a connection as the page shows it. It never carries the key.
type Conn struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Program  string `json:"program"`
	Created  int64  `json:"created"`
	LastUsed int64  `json:"lastUsed"`
	Calls    int    `json:"calls"`
	Original bool   `json:"original,omitempty"`
}

// Entry is one message a connected program queued.
type Entry struct {
	At       int64  `json:"at"`
	ConnID   string `json:"connId"`
	Name     string `json:"name"`
	OutboxID string `json:"outboxId"`
	To       string `json:"to"`
	Subject  string `json:"subject"`
	State    string `json:"state"` // waiting, sent, failed, undone, or done for a change that is not a send
	// Text and N describe a change to mail that is not a send, as a phrase with {n} in it and how many conversations it touched.
	Text string `json:"text,omitempty"`
	N    int    `json:"n,omitempty"`
}

// Manager keeps the connections in the app's settings table.
type Manager struct {
	st  Settings
	dir string

	mu       sync.Mutex
	original string // the Original key
	seen     map[string]time.Time
}

// New opens the manager. dir is the data directory, where the Original key and mcp.json live.
func New(st Settings, dir, originalKey string) *Manager {
	return &Manager{st: st, dir: dir, original: originalKey, seen: map[string]time.Time{}}
}

func hash(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func (m *Manager) load() doc {
	var d doc
	_ = json.Unmarshal([]byte(m.st.Setting(keyList, "{}")), &d)
	return d
}

func (m *Manager) save(d doc) error {
	b, _ := json.Marshal(d)
	return m.st.SetSetting(keyList, string(b))
}

func newKey() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return "hm_" + hex.EncodeToString(b)
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Create makes a connection and returns its key. The key is shown once; only its hash is kept.
func (m *Manager) Create(name, program string) (Conn, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		if p, ok := ProgramByID(program); ok {
			name = p.Name
		} else {
			name = "Connection"
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.load()
	// two connections of one program get distinct names so the list and the outbox can tell them apart
	base, n := name, 2
	for taken(d, name) {
		name = base + " " + itoa(n)
		n++
	}
	key := newKey()
	r := record{ID: newID(), Name: name, Program: program, Hash: hash(key), Created: time.Now().UnixMilli()}
	d.Items = append(d.Items, r)
	if err := m.save(d); err != nil {
		return Conn{}, "", err
	}
	return pub(r), key, nil
}

func taken(d doc, name string) bool {
	if strings.EqualFold(name, "Original") {
		return true
	}
	for _, r := range d.Items {
		if strings.EqualFold(r.Name, name) {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func pub(r record) Conn {
	return Conn{ID: r.ID, Name: r.Name, Program: r.Program, Created: r.Created, LastUsed: r.LastUsed, Calls: r.Calls}
}

// List returns the Original connection first, then the others in the order they were made.
func (m *Manager) List() []Conn {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.load()
	o := Conn{ID: OriginalID, Name: "Original", Program: "other", Created: d.Original.Created, LastUsed: d.Original.LastUsed, Calls: d.Original.Calls, Original: true}
	out := []Conn{o}
	for _, r := range d.Items {
		out = append(out, pub(r))
	}
	return out
}

// Name is the name of a connection by id, empty when it is not one.
func (m *Manager) Name(id string) string {
	if id == "" {
		return ""
	}
	if id == OriginalID {
		return "Original"
	}
	if id == AssistantID {
		return AssistantName
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.load().Items {
		if r.ID == id {
			return r.Name
		}
	}
	return ""
}

// Revoke takes a connection away. Its key stops working at once.
func (m *Manager) Revoke(id string) error {
	if id == OriginalID {
		return errors.New("the Original connection is reset, not removed")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.load()
	out := d.Items[:0]
	found := false
	for _, r := range d.Items {
		if r.ID == id {
			found = true
			continue
		}
		out = append(out, r)
	}
	if !found {
		return errors.New("no such connection")
	}
	d.Items = out
	return m.save(d)
}

// Rename changes the name a connection goes by in the list and the outbox.
func (m *Manager) Rename(id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || id == OriginalID {
		return errors.New("give it a name")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.load()
	for i := range d.Items {
		if d.Items[i].ID == id {
			d.Items[i].Name = name
			return m.save(d)
		}
	}
	return errors.New("no such connection")
}

// ResetOriginal gives the Original connection a new key and writes it to mcp-token and mcp.json, so the command line keeps working and
// every other program that held the old key stops.
func (m *Manager) ResetOriginal(url string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	if err := os.WriteFile(filepath.Join(m.dir, "mcp-token"), []byte(tok+"\n"), 0o600); err != nil {
		return err
	}
	info, _ := json.MarshalIndent(map[string]string{"url": url, "token": tok}, "", "  ")
	if err := os.WriteFile(filepath.Join(m.dir, "mcp.json"), info, 0o600); err != nil {
		return err
	}
	m.original = tok
	return nil
}

// OriginalKey is the Original connection's key, for the settings page that has always shown it.
func (m *Manager) OriginalKey() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.original
}

// Verify is the token check the MCP endpoint uses. It reports which connection the key belongs to.
func (m *Manager) Verify(_ context.Context, tok string, _ *http.Request) (*auth.TokenInfo, error) {
	if tok == "" {
		return nil, auth.ErrInvalidToken
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	id := ""
	if subtle.ConstantTimeCompare([]byte(tok), []byte(m.original)) == 1 {
		id = OriginalID
	} else {
		h := hash(tok)
		d := m.load()
		for _, r := range d.Items {
			if subtle.ConstantTimeCompare([]byte(h), []byte(r.Hash)) == 1 {
				id = r.ID
				break
			}
		}
	}
	if id == "" {
		return nil, auth.ErrInvalidToken
	}
	m.touchLocked(id)
	return &auth.TokenInfo{UserID: id, Expiration: time.Now().Add(time.Hour)}, nil
}

// touchLocked records a use, at most every few seconds so a busy program does not write on every call.
func (m *Manager) touchLocked(id string) {
	now := time.Now()
	if t, ok := m.seen[id]; ok && now.Sub(t) < 5*time.Second {
		return
	}
	m.seen[id] = now
	d := m.load()
	if id == OriginalID {
		if d.Original.Created == 0 {
			d.Original.Created = now.UnixMilli()
		}
		d.Original.LastUsed, d.Original.Calls = now.UnixMilli(), d.Original.Calls+1
	} else {
		for i := range d.Items {
			if d.Items[i].ID == id {
				d.Items[i].LastUsed, d.Items[i].Calls = now.UnixMilli(), d.Items[i].Calls+1
			}
		}
	}
	_ = m.save(d)
}

// ---- messages a connected program sent ----

// LogSend records that a connection queued a message.
func (m *Manager) LogSend(connID, outboxID, to, subject string) {
	if connID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	log := m.loadLog()
	name := "Original"
	if connID == AssistantID {
		name = AssistantName
	} else if connID != OriginalID {
		name = ""
		for _, r := range m.load().Items {
			if r.ID == connID {
				name = r.Name
			}
		}
		if name == "" {
			name = "A connection"
		}
	}
	log = append(log, Entry{At: time.Now().UnixMilli(), ConnID: connID, Name: name, OutboxID: outboxID, To: to, Subject: subject, State: "waiting"})
	if len(log) > maxLog {
		log = log[len(log)-maxLog:]
	}
	m.saveLog(log)
}

// SetState records what became of a queued message: sent or failed.
func (m *Manager) SetState(outboxID, state string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	log := m.loadLog()
	for i := range log {
		if log[i].OutboxID == outboxID {
			log[i].State = state
			m.saveLog(log)
			return
		}
	}
}

// Activity returns the recent sends, newest first. queued is the set of outbox ids still waiting, so a message that is no longer in the
// outbox and was never reported sent reads as undone.
func (m *Manager) Activity(queued map[string]string) []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	log := m.loadLog()
	out := make([]Entry, 0, len(log))
	for i := len(log) - 1; i >= 0; i-- {
		e := log[i]
		if st, ok := queued[e.OutboxID]; ok {
			e.State = st
		} else if e.State == "waiting" {
			e.State = "undone"
		}
		out = append(out, e)
	}
	return out
}

func (m *Manager) loadLog() []Entry {
	var l []Entry
	_ = json.Unmarshal([]byte(m.st.Setting(keyActivity, "[]")), &l)
	return l
}

func (m *Manager) saveLog(l []Entry) {
	b, _ := json.Marshal(l)
	_ = m.st.SetSetting(keyActivity, string(b))
}

// AssistantID is the caller the assistant panel inside the app uses. It is not a connection a person can revoke; it is the app itself.
const AssistantID = "assistant"

// AssistantName is what the outbox and the activity list call it.
const AssistantName = "Halyard assistant"

// Via names who queued an outbox message, empty when nobody connected did.
func (m *Manager) Via(outboxID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.loadLog() {
		if e.OutboxID == outboxID {
			return e.Name
		}
	}
	return ""
}

// Watch follows the engine's events and marks a connection's message sent or failed when the outbox reports it. subscribe is the engine's
// Subscribe.
func (m *Manager) Watch(subscribe func() (chan engine.Event, func())) {
	ch, _ := subscribe()
	go func() {
		for ev := range ch {
			switch ev.Type {
			case "sent":
				m.SetState(ev.ID, "sent")
			case "error":
				m.SetState(ev.ID, "failed")
			}
		}
	}()
}

// LogChange records that a connection or the assistant changed mail without sending it, such as moving conversations to the Trash.
func (m *Manager) LogChange(connID, text string, n int) {
	if connID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	name := m.nameLocked(connID)
	log := m.loadLog()
	log = append(log, Entry{At: time.Now().UnixMilli(), ConnID: connID, Name: name, State: "done", Text: text, N: n})
	if len(log) > maxLog {
		log = log[len(log)-maxLog:]
	}
	m.saveLog(log)
}

func (m *Manager) nameLocked(connID string) string {
	switch connID {
	case AssistantID:
		return AssistantName
	case OriginalID:
		return "Original"
	}
	for _, r := range m.load().Items {
		if r.ID == connID {
			return r.Name
		}
	}
	return "A connection"
}
