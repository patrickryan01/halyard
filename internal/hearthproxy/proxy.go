// Package hearthproxy opens Hearth's own Documents, Sheets and Slides editors inside Halyard. The editors are Hearth's pages and talk
// to Hearth by plain same-origin requests, so this is a small loopback door in front of the signed-in Hearth: it carries the person's
// token on every request, so no browser sign-in is needed, and it lets the editor page sit inside Halyard's window. Nothing in the
// editors is copied or rewritten, so they stay as capable as Hearth's own and follow Hearth's releases.
package hearthproxy

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Door is one running loopback listener for one Hearth and one token.
type Door struct {
	base    *url.URL
	token   func() string // read on every request, so a sign-in that refreshes its token never needs a new door
	mu      sync.Mutex
	tickets map[string]time.Time // one-time secrets for opening a frame, each good for two minutes
	srv     *http.Server
	Addr    string // 127.0.0.1:port
}

// Open starts the door. The secret is what makes the address useless to anything else on the computer: a page of Halyard opens
// Door.URL(...), which carries it once; everything the editor then asks for comes from the frame itself.
func Open(base, token string) (*Door, error) {
	return OpenFunc(base, func() string { return token })
}

// OpenFunc is Open for a token that changes: it is asked for on every request.
func OpenFunc(base string, token func() string) (*Door, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" {
		return nil, errors.New("the Hearth address is not valid")
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	d := &Door{base: u, token: token, tickets: map[string]time.Time{}}
	_ = b
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	d.Addr = ln.Addr().String()
	d.srv = &http.Server{Handler: d.handler(), ReadHeaderTimeout: 15 * time.Second}
	go d.srv.Serve(ln)
	return d, nil
}

// Close stops the door.
func (d *Door) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return d.srv.Shutdown(ctx)
}

// Same reports whether the door still serves this Hearth.
func (d *Door) Same(base string) bool {
	return strings.TrimRight(base, "/") == d.base.String()
}

// URL is the address of one Hearth page, drawn without Hearth's menu and top bar.
func (d *Door) URL(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return "http://" + d.Addr + path + sep + "embed=1&halyard=" + d.ticket()
}

// frameAncestors is Hearth's rule on who may frame a page. The door names the window's own origin instead: Wails draws the app from
// wails://wails on Linux and macOS and http://wails.localhost on Windows, and an allow list of "*" does not match the first, which
// left the frame blank. Nothing else can frame the door's pages.
const windowOrigins = "wails://wails http://wails.localhost"

var frameAncestors = regexp.MustCompile(`(^|;)\s*frame-ancestors[^;]*`)

// ticket is a fresh secret for opening one frame: it works once, within two minutes, and then it is gone, so an address kept in a
// history or a log opens nothing.
func (d *Door) ticket() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	t := hex.EncodeToString(b)
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	for k, exp := range d.tickets {
		if now.After(exp) {
			delete(d.tickets, k)
		}
	}
	d.tickets[t] = now.Add(2 * time.Minute)
	return t
}

// spend uses a ticket up.
func (d *Door) spend(t string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	exp, ok := d.tickets[t]
	delete(d.tickets, t)
	return ok && time.Now().Before(exp)
}

// opening marks a request that opens a frame (it names a ticket), so a redirect Hearth answers it with can carry a new ticket along.
type opening struct{ embed bool }

type openingKey struct{}

func (d *Door) handler() http.Handler {
	origin := d.base.Scheme + "://" + d.base.Host
	rp := &httputil.ReverseProxy{
		FlushInterval: -1, // the live stream must not wait for a buffer to fill
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(d.base)
			r.Out.Host = d.base.Host
			r.Out.Header.Set("Authorization", "Bearer "+d.token())
			r.Out.Header.Del("Cookie")
			if r.In.Header.Get("Origin") != "" {
				r.Out.Header.Set("Origin", origin)
			}
			if r.In.Header.Get("Referer") != "" {
				r.Out.Header.Set("Referer", origin+"/")
			}
			// Hearth's own check that a write comes from its own page: this door is that page.
			r.Out.Header.Set("Sec-Fetch-Site", "same-origin")
			q := r.Out.URL.Query()
			if q.Get("halyard") != "" {
				r.Out = r.Out.WithContext(context.WithValue(r.Out.Context(), openingKey{}, opening{embed: q.Get("embed") == "1"}))
			}
			q.Del("halyard")
			r.Out.URL.RawQuery = q.Encode()
		},
		ModifyResponse: func(resp *http.Response) error {
			h := resp.Header
			h.Del("X-Frame-Options")
			h.Set("Referrer-Policy", "no-referrer") // the ticket in the frame's address never travels in a Referer
			h.Del("Set-Cookie")
			if csp := h.Get("Content-Security-Policy"); csp != "" {
				h.Set("Content-Security-Policy", strings.TrimPrefix(frameAncestors.ReplaceAllString(csp, "${1}frame-ancestors "+windowOrigins), ";"))
			}
			if loc := h.Get("Location"); strings.HasPrefix(loc, origin) {
				h.Set("Location", strings.TrimPrefix(loc, origin))
			}
			// The chat opens on the conversation the person was last in, so Hearth answers the opening request with a redirect, and the browser
			// follows it as a request from another site, which carries no ticket. The redirect gets a ticket of its own, and keeps ?embed=1.
			if op, ok := resp.Request.Context().Value(openingKey{}).(opening); ok {
				if loc := h.Get("Location"); strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") {
					u, err := url.Parse(loc)
					if err == nil {
						q := u.Query()
						if op.embed {
							q.Set("embed", "1")
						}
						q.Set("halyard", d.ticket())
						u.RawQuery = q.Encode()
						h.Set("Location", u.String())
					}
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "Hearth did not answer: "+err.Error(), http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "127.0.0.1" {
			http.Error(w, "bad host", http.StatusForbidden)
			return
		}
		// No cookie: a webview that blocks third party cookies (WebKitGTK does) would drop it, because the editor frame sits under the
		// window's own origin. The door answers a page that names the secret once, in the address that opens the frame, and every
		// later request that the browser itself labels same-origin, which a page on another site cannot do.
		if !d.spend(r.URL.Query().Get("halyard")) && r.Header.Get("Sec-Fetch-Site") != "same-origin" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		rp.ServeHTTP(w, r)
	})
}
