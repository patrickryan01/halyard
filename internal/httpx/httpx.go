// Package httpx is the small JSON-over-HTTP client the Google, Microsoft and
// JMAP plugins share: bearer auth, retry with backoff on 429 and 5xx, and
// errors that carry what the server said.
package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	HTTP  *http.Client
	Token func(ctx context.Context) (string, error)
	// Wait is called before each pause for a retry, with why ("slow" when the server asked for fewer requests, "silent" when it did
	// not answer or failed) and how long the pause is, so the window can say what the sync is waiting for.
	Wait func(ctx context.Context, why string, d time.Duration)
}

// attempts is how many times one request is tried. The pauses between tries grow to a minute, so a server that throttles for a
// minute or two is waited out instead of failing the sync.
const attempts = 8

type Error struct {
	Status int
	Body   string
}

func (e *Error) Error() string { return fmt.Sprintf("http %d: %s", e.Status, trunc(e.Body, 300)) }

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func New(tok func(context.Context) (string, error)) *Client {
	return &Client{HTTP: &http.Client{Timeout: 60 * time.Second}, Token: tok}
}

// Do sends a request with a JSON body (or raw bytes when raw is set) and
// decodes a JSON reply into out when out is non-nil.
func (c *Client) Do(ctx context.Context, method, url string, body any, hdr map[string]string, out any) error {
	var payload []byte
	switch b := body.(type) {
	case nil:
	case []byte:
		payload = b
	default:
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	var last error
	for attempt := 0; attempt < attempts; attempt++ {
		tok, err := c.Token(ctx)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		if payload != nil {
			if _, ok := body.([]byte); !ok {
				req.Header.Set("Content-Type", "application/json")
			}
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			last = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.pause(ctx, attempt, "silent", "")
			continue
		}
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if retriable(resp.StatusCode, rb) {
			last = &Error{resp.StatusCode, string(rb)}
			why := "silent"
			if resp.StatusCode == 429 || resp.StatusCode == 403 {
				why = "slow"
			}
			c.pause(ctx, attempt, why, retryAfterOf(resp.Header.Get("Retry-After"), rb))
			continue
		}
		if resp.StatusCode >= 300 {
			return &Error{resp.StatusCode, string(rb)}
		}
		if out == nil || len(rb) == 0 {
			return nil
		}
		if raw, ok := out.(*[]byte); ok {
			*raw = rb
			return nil
		}
		return json.Unmarshal(rb, out)
	}
	return last
}

// retriable says whether a reply is worth another try: a throttle (429, or Google's 403 for a per-user rate or quota), a request the server
// gave up on (408) or a server error.
func retriable(status int, body []byte) bool {
	switch {
	case status == 429 || status == 408 || status >= 500:
		return true
	case status == 403:
		b := strings.ToLower(string(body))
		return strings.Contains(b, "ratelimitexceeded") || strings.Contains(b, "userratelimitexceeded") || strings.Contains(b, "quotaexceeded") || strings.Contains(b, "rate limit") || strings.Contains(b, "too many")
	}
	return false
}

// IsThrottle reports whether err is a throttle that outlasted every try.
func IsThrottle(err error) bool {
	e, ok := err.(*Error)
	return ok && retriable(e.Status, []byte(e.Body))
}

func (c *Client) pause(ctx context.Context, attempt int, why, retryAfter string) {
	d := backoff(attempt, retryAfter)
	if attempt == attempts-1 {
		return // the last try failed: no pause, the error goes up
	}
	if c.Wait != nil {
		c.Wait(ctx, why, d)
	}
	sleep(ctx, d)
}

var afterRe = regexp.MustCompile(`(?i)retry after ([0-9T:.\-]+Z)`)

// retryAfterOf is the server's own advice, from the Retry-After header or, for Google, the "Retry after <time>" in the message.
func retryAfterOf(header string, body []byte) string {
	if header != "" {
		return header
	}
	if m := afterRe.FindSubmatch(body); m != nil {
		return string(m[1])
	}
	return ""
}

func backoff(attempt int, retryAfter string) time.Duration {
	if n, err := strconv.Atoi(retryAfter); err == nil && n > 0 {
		if n > 120 {
			n = 120
		}
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(retryAfter); err == nil {
		return clamp(time.Until(t))
	}
	if t, err := time.Parse(time.RFC3339, retryAfter); err == nil {
		return clamp(time.Until(t))
	}
	d := time.Duration(1<<attempt) * 500 * time.Millisecond
	if d > time.Minute {
		d = time.Minute
	}
	return d
}

func clamp(d time.Duration) time.Duration {
	if d < time.Second {
		return time.Second
	}
	if d > 2*time.Minute {
		return 2 * time.Minute
	}
	return d
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func IsStatus(err error, code int) bool {
	e, ok := err.(*Error)
	return ok && e.Status == code
}
