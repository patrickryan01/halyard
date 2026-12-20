// Package hearthproxy opens Hearth's own Documents, Sheets and Slides editors inside Halyard. The editors are Hearth's pages and talk
// to Hearth by plain same-origin requests, so this puts the signed-in Hearth behind the window's own address: the editor frame is
// loaded from /hearth-frame/..., and what the frame then asks for goes to Hearth with the person's token on it. Because the frame has
// the window's own origin, no webview treats it as mixed or third party content, and nothing listens on another port. Nothing in the
// editors is copied or rewritten, so they stay as capable as Hearth's own and follow Hearth's releases.
package hearthproxy

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
)

const (
	// Prefix is the path an editor frame is first loaded from.
	Prefix     = "/hearth-frame"
	cookieName = "halyard_frame"
)

// Frame is the door to one Hearth for one token.
type Frame struct {
	base   *url.URL
	token  string
	secret string
	rp     *httputil.ReverseProxy
}

// New makes the door for one Hearth and one token.
func New(base, token string) (*Frame, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" {
		return nil, errors.New("the Hearth address is not valid")
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	f := &Frame{base: u, token: token, secret: hex.EncodeToString(b)}
	f.rp = f.proxy()
	return f, nil
}

// Same reports whether the door still serves this Hearth with this token.
func (f *Frame) Same(base, token string) bool {
	return strings.TrimRight(base, "/") == f.base.String() && token == f.token
}

// URL is the address that opens one Hearth page as an editor on its own, with no Hearth menu or top bar. It carries the secret
// once; the frame holds it in a cookie of the window's own origin after that.
func (f *Frame) URL(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return Prefix + path + sep + "embed=1&halyard=" + f.secret
}

// Holds reports whether a request comes from an editor frame this door opened.
func (f *Frame) Holds(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(f.secret)) == 1
}

// Open serves the first load of an editor frame: the secret in the address, then the page itself from Hearth.
func (f *Frame) Open(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("halyard")), []byte(f.secret)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: f.secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	r.URL.Path = strings.TrimPrefix(r.URL.Path, Prefix)
	if r.URL.RawPath != "" {
		r.URL.RawPath = strings.TrimPrefix(r.URL.RawPath, Prefix)
	}
	f.rp.ServeHTTP(w, r)
}

// Serve answers a request from an editor frame that Hearth should handle.
func (f *Frame) Serve(w http.ResponseWriter, r *http.Request) { f.rp.ServeHTTP(w, r) }

var frameAncestors = regexp.MustCompile(`(^|;)\s*frame-ancestors[^;]*`)

func (f *Frame) proxy() *httputil.ReverseProxy {
	origin := f.base.Scheme + "://" + f.base.Host
	return &httputil.ReverseProxy{
		FlushInterval: -1, // the live stream must not wait for a buffer to fill
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(f.base)
			r.Out.Host = f.base.Host
			r.Out.Header.Set("Authorization", "Bearer "+f.token)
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
			q.Del("halyard")
			r.Out.URL.RawQuery = q.Encode()
		},
		ModifyResponse: func(resp *http.Response) error {
			h := resp.Header
			h.Del("X-Frame-Options")
			h.Del("Set-Cookie")
			if csp := h.Get("Content-Security-Policy"); csp != "" {
				h.Set("Content-Security-Policy", strings.TrimPrefix(frameAncestors.ReplaceAllString(csp, "${1}frame-ancestors 'self'"), ";"))
			}
			if loc := h.Get("Location"); strings.HasPrefix(loc, origin) {
				h.Set("Location", strings.TrimPrefix(loc, origin))
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "Hearth did not answer: "+err.Error(), http.StatusBadGateway)
		},
	}
}
