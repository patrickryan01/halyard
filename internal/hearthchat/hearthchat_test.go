package hearthchat

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWatchRingsOnChatEventsOnlyAndComesBack(t *testing.T) {
	var conns atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", 401)
			return
		}
		n := conns.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: build\ndata: abc\n\n")
		fmt.Fprint(w, "event: message\ndata: {}\n\n")
		fmt.Fprintf(w, "event: chat\ndata: {\"channel\":\"c%d\",\"name\":\"general\",\"kind\":\"channel\",\"author\":\"Jeff\",\"excerpt\":\"hi\",\"mention\":true}\n\n", n)
		w.(http.Flusher).Flush()
		// the first stream drops, the second stays open
		if n > 1 {
			<-r.Context().Done()
		}
	}))
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	got := make(chan Chat, 4)
	go Watch(ctx, h.URL, func() string { return "tok" }, func(c Chat) { got <- c }, nil)
	for _, want := range []string{"c1", "c2"} {
		select {
		case c := <-got:
			if c.Channel != want || c.Title() != "Jeff in #general" || c.Body() != "hi" || !c.Mention {
				t.Fatalf("got %+v", c)
			}
		case <-ctx.Done():
			t.Fatalf("no message %s: the watcher did not come back after the drop", want)
		}
	}
}

func TestWatchStopsOnADeadToken(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 401) }))
	defer h.Close()
	if err := Watch(context.Background(), h.URL, func() string { return "bad" }, func(Chat) {}, nil); err != ErrSignedOut {
		t.Fatalf("got %v", err)
	}
}

func TestTitles(t *testing.T) {
	if (Chat{Kind: "dm", Author: "Eric"}).Title() != "Eric" || (Chat{Author: "Eric"}).Title() != "Eric in chat" {
		t.Fatal("titles")
	}
}

func TestUnread(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", 401)
			return
		}
		fmt.Fprint(w, `{"unread":7}`)
	}))
	defer h.Close()
	n, err := Unread(context.Background(), http.DefaultClient, h.URL, "tok")
	if err != nil || n != 7 {
		t.Fatal(n, err)
	}
	if _, err := Unread(context.Background(), http.DefaultClient, h.URL, "x"); err != ErrSignedOut {
		t.Fatal(err)
	}
}

func TestWatchEventsHandsOpenRequestsToTheWindow(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: open\ndata: {\"id\":\"../etc\",\"kind\":\"sheet\",\"title\":\"x\"}\n\n")
		fmt.Fprint(w, "event: open\ndata: {\"id\":\"d1\",\"kind\":\"sheet\",\"title\":\"Plan\"}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	got := make(chan Open, 4)
	go WatchEvents(ctx, h.URL, func() string { return "tok" }, Handlers{Open: func(o Open) { got <- o }}, nil)
	select {
	case o := <-got:
		if o.ID != "d1" || o.Kind != "sheet" || o.Title != "Plan" {
			t.Fatalf("got %+v (an id with a slash must never reach the window)", o)
		}
	case <-ctx.Done():
		t.Fatal("no open request arrived")
	}
}
