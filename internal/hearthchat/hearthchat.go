// Package hearthchat is Halyard's side of the one Hearth chat. The chat itself is Hearth's own page, drawn in the window through the
// loopback door (internal/hearthproxy), so every channel, direct message, mute and emoji is exactly Hearth's. What the window cannot
// do from inside a frame is ring when it is in the background or closed, so this watches the person's own live stream in Hearth and
// hands each message that should ring to the same notification path new mail uses.
package hearthchat

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Chat is one message Hearth says should ring: Hearth has already applied the person's own choices for that conversation (all, mentions
// or off, and a timed mute), so everything that arrives here is meant to be heard.
type Chat struct {
	Channel string `json:"channel"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Author  string `json:"author"`
	Excerpt string `json:"excerpt"`
	Mention bool   `json:"mention"`
}

// Title is the line a notification carries: the person for a direct message, otherwise who wrote it and where.
func (c Chat) Title() string {
	if c.Kind == "dm" {
		return c.Author
	}
	if c.Name != "" {
		return c.Author + " in #" + c.Name
	}
	return c.Author + " in chat"
}

// Body is the message's first line.
func (c Chat) Body() string {
	if strings.TrimSpace(c.Excerpt) == "" {
		return "sent a message"
	}
	return c.Excerpt
}

// Open is a file an assistant asked Hearth to put on this person's screen: Hearth sends it down the same stream, addressed to the
// person alone, and Halyard opens it in its own Documents, Sheets or Slides.
type Open struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
}

// Handlers are what the stream's events are handed to. A nil one is not listened for.
type Handlers struct {
	Chat func(Chat)
	Open func(Open)
}

// ErrSignedOut is a token Hearth no longer accepts.
var ErrSignedOut = errors.New("Hearth does not accept this token")

// Unread is the number Hearth shows on its own Chat entry.
func Unread(ctx context.Context, hc *http.Client, base, token string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/chat/api/unread", nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	res, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return 0, ErrSignedOut
	}
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("Hearth answered %d", res.StatusCode)
	}
	var d struct {
		Unread int `json:"unread"`
	}
	if err := json.NewDecoder(res.Body).Decode(&d); err != nil {
		return 0, err
	}
	return d.Unread, nil
}

// Watch holds Hearth's live stream open and calls fn for each message that should ring, until ctx ends. A dropped stream is opened
// again after a short wait that grows to a minute, so a Hearth that restarts or a network that comes back needs nothing from the person.
// Only events that arrive on the open stream ring, never old ones, so opening Halyard does not replay the day.
func Watch(ctx context.Context, base string, token func() string, fn func(Chat), onState func(connected bool)) error {
	return WatchEvents(ctx, base, token, Handlers{Chat: fn}, onState)
}

// WatchEvents is Watch for every event Halyard listens to on the stream.
func WatchEvents(ctx context.Context, base string, token func() string, h Handlers, onState func(connected bool)) error {
	hc := &http.Client{} // no overall timeout: the stream stays open for hours
	wait := 2 * time.Second
	for ctx.Err() == nil {
		opened, err := stream(ctx, hc, base, token, h, onState)
		if errors.Is(err, ErrSignedOut) {
			return err
		}
		if opened {
			wait = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		if wait < time.Minute {
			wait *= 2
		}
	}
	return ctx.Err()
}

func stream(ctx context.Context, hc *http.Client, base string, token func() string, h Handlers, onState func(bool)) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/events", nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+token())
	req.Header.Set("Accept", "text/event-stream")
	res, err := hc.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return false, ErrSignedOut
	}
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("Hearth answered %d", res.StatusCode)
	}
	if onState != nil {
		onState(true)
		defer onState(false)
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	name, data := "", ""
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			switch {
			case name == "chat" && data != "" && h.Chat != nil:
				var c Chat
				if json.Unmarshal([]byte(data), &c) == nil && c.Channel != "" {
					h.Chat(c)
				}
			case name == "open" && data != "" && h.Open != nil:
				var o Open
				if json.Unmarshal([]byte(data), &o) == nil && o.ID != "" && !strings.ContainsAny(o.ID, "/?#") {
					h.Open(o)
				}
			}
			name, data = "", ""
		case strings.HasPrefix(line, "event:"):
			name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if data != "" {
				data += "\n"
			}
			data += strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " ")
		}
	}
	return true, sc.Err()
}
