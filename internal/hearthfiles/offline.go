package hearthfiles

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Offline keeps what the person opened and what they sent while Hearth could not be reached. The copy of an opened file and the last
// folder lists live under Dir/cache, and uploads and saves that could not go wait in Dir/queue until Hearth answers. It is not a
// sync folder: nothing here is a second home for a file, only what is needed to keep working on a train.
type Offline struct {
	Dir string
	mu  sync.Mutex
}

func (o *Offline) enabled() bool { return o != nil && o.Dir != "" }

func safe(id string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, id)
}

func (o *Offline) put(sub, name string, b []byte) {
	if !o.enabled() {
		return
	}
	d := filepath.Join(o.Dir, sub)
	if os.MkdirAll(d, 0o700) != nil {
		return
	}
	tmp := filepath.Join(d, name+".tmp")
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, filepath.Join(d, name))
	}
}

func (o *Offline) get(sub, name string) ([]byte, bool) {
	if !o.enabled() {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(o.Dir, sub, name))
	return b, err == nil
}

// KeepFile remembers the bytes of a file the person opened.
func (o *Offline) KeepFile(id string, b []byte) { o.put("cache", "file-"+safe(id), b) }

// KeptFile is the last copy of a file that was opened.
func (o *Offline) KeptFile(id string) ([]byte, bool) { return o.get("cache", "file-"+safe(id)) }

// KeepList remembers an answer (the folder tree, or the files in a folder) as it was sent to the window.
func (o *Offline) KeepList(key string, b []byte) { o.put("cache", "list-"+safe(key), b) }

// KeptList is the last answer for key.
func (o *Offline) KeptList(key string) ([]byte, bool) { return o.get("cache", "list-"+safe(key)) }

// Item is one upload or save waiting for Hearth. Op is upload (a new PDF in Space) or save (new bytes for FileID).
type Item struct {
	ID     string    `json:"id"`
	Op     string    `json:"op"`
	Space  string    `json:"space,omitempty"`
	Title  string    `json:"title,omitempty"`
	Name   string    `json:"name"`
	FileID string    `json:"fileId,omitempty"`
	Added  time.Time `json:"added"`
	Error  string    `json:"error,omitempty"` // set when Hearth refused it (not when it was unreachable)
	Failed bool      `json:"failed,omitempty"`
}

// Enqueue stores a piece of work and its bytes.
func (o *Offline) Enqueue(it Item, data []byte) (Item, error) {
	if !o.enabled() {
		return it, ErrUnreachable
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	var r [8]byte
	_, _ = rand.Read(r[:])
	it.ID = hex.EncodeToString(r[:])
	it.Added = time.Now().UTC()
	meta, _ := json.Marshal(it)
	o.put("queue", it.ID+".json", meta)
	o.put("queue", it.ID+".bin", data)
	return it, nil
}

// Pending lists the waiting work, oldest first.
func (o *Offline) Pending() []Item {
	out := []Item{}
	if !o.enabled() {
		return out
	}
	es, _ := os.ReadDir(filepath.Join(o.Dir, "queue"))
	for _, e := range es {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(o.Dir, "queue", e.Name()))
		var it Item
		if err == nil && json.Unmarshal(b, &it) == nil {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Added.Before(out[j].Added) })
	return out
}

// Discard drops a piece of waiting work.
func (o *Offline) Discard(id string) {
	if !o.enabled() {
		return
	}
	id = safe(id)
	_ = os.Remove(filepath.Join(o.Dir, "queue", id+".json"))
	_ = os.Remove(filepath.Join(o.Dir, "queue", id+".bin"))
}

// Drain sends what is waiting, oldest first, and stops at the first sign that Hearth is still out of reach. Work Hearth refuses is kept,
// marked failed with the reason, so it is never lost silently. It returns how many went through.
func (o *Offline) Drain(ctx context.Context, c *Client) int {
	if !o.enabled() {
		return 0
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	done := 0
	for _, it := range o.Pending() {
		if it.Failed {
			continue
		}
		data, err := os.ReadFile(filepath.Join(o.Dir, "queue", it.ID+".bin"))
		if err != nil {
			o.Discard(it.ID)
			continue
		}
		switch it.Op {
		case "upload":
			_, err = c.Upload(ctx, it.Space, it.Title, it.Name, data)
		case "save":
			err = c.Save(ctx, it.FileID, it.Name, data)
		}
		if IsUnreachable(err) {
			return done
		}
		if err != nil {
			it.Failed, it.Error = true, err.Error()
			meta, _ := json.Marshal(it)
			o.put("queue", it.ID+".json", meta)
			continue
		}
		o.Discard(it.ID)
		done++
	}
	return done
}
