package api

// Signing in to Hearth with Vord, the staff sign-in every other app of ours uses, in place of a pasted Hearth token. The system browser does
// the sign-in (authorization code, PKCE S256, no secret, a loopback callback), and the refresh token is kept in the core's own secret store
// (the operating system's keyring), never only in a web view, so an upgrade or a cleared web view cannot drop it. Hearth names the Vord realm
// and client in /halyard/config, so the person types one address and nothing else.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/patrickryan01/halyard/internal/oauth"
	"github.com/patrickryan01/halyard/internal/platform"
	"github.com/patrickryan01/halyard/internal/secret"
)

const hearthVordKey, hearthVordCfgKey = "hearth:vord", "hearth_vord"

// vordPorts are the loopback ports Halyard's Vord client has registered, tried in order.
var vordPorts = []int{49170, 49171, 49172, 49173, 49174}

type keyed struct {
	st  *secret.Store
	key string
}

func (k keyed) Get() ([]byte, error) { return k.st.Get(k.key) }
func (k keyed) Put(b []byte) error   { return k.st.Put(k.key, b) }

// hearthSignin is what Hearth says about signing in to it.
type hearthSignin struct {
	Issuer   string `json:"issuer"`
	ClientID string `json:"client_id"`
}

func vordConfig(si hearthSignin) oauth.Config {
	iss := strings.TrimRight(si.Issuer, "/")
	return oauth.Config{ClientID: si.ClientID, AuthURL: iss + "/protocol/openid-connect/auth", TokenURL: iss + "/protocol/openid-connect/token",
		Scopes: []string{"openid", "offline_access"}, Ports: vordPorts}
}

// vordSource is the token source of the Vord sign-in kept for this Hearth, or nil when the person signed in with a token instead.
func (s *Server) vordSource() *oauth.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vord != nil {
		return s.vord
	}
	raw := s.Eng.St.Setting(hearthVordCfgKey, "")
	if raw == "" {
		return nil
	}
	var si hearthSignin
	if json.Unmarshal([]byte(raw), &si) != nil || si.Issuer == "" {
		return nil
	}
	if _, err := s.Eng.Sec.Get(hearthVordKey); err != nil {
		return nil
	}
	s.vord = &oauth.Source{Cfg: vordConfig(si), Sec: keyed{s.Eng.Sec, hearthVordKey}}
	return s.vord
}

// hearthSigninConfig asks Hearth how to sign in to it.
func hearthSigninConfig(ctx context.Context, base string) (hearthSignin, error) {
	var si hearthSignin
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/halyard/config", nil)
	if err != nil {
		return si, err
	}
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return si, errors.New("Hearth did not answer at that address")
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != 200 || json.Unmarshal(b, &si) != nil || si.Issuer == "" || si.ClientID == "" {
		return si, errors.New("that Hearth does not offer sign in with Vord yet")
	}
	return si, nil
}

type vordPending struct {
	p   *oauth.Pending
	cfg oauth.Config
	si  hearthSignin
	url string
}

func (s *Server) vordRoutes(h func(string, func(http.ResponseWriter, *http.Request))) {
	// Starts the sign-in: opens the system browser on Vord's page and answers with the address, in case the browser did not open.
	h("POST /api/hearth/vord/start", call(s, func(ctx context.Context, in struct {
		URL string `json:"url"`
	}) (any, error) {
		base := strings.TrimRight(strings.TrimSpace(in.URL), "/")
		if base == "" {
			return nil, errors.New("type the address of your Hearth")
		}
		si, err := hearthSigninConfig(ctx, base)
		if err != nil {
			return nil, err
		}
		cfg := vordConfig(si)
		p, err := oauth.Start(cfg)
		if err != nil {
			return nil, err
		}
		id := fmt.Sprintf("v%d", time.Now().UnixNano())
		s.mu.Lock()
		if s.vordPend == nil {
			s.vordPend = map[string]*vordPending{}
		}
		s.vordPend[id] = &vordPending{p: p, cfg: cfg, si: si, url: base}
		s.mu.Unlock()
		if err := platform.OpenURL(p.URL); err != nil {
			// the window shows the address instead
			return map[string]string{"id": id, "url": p.URL, "opened": "no"}, nil
		}
		return map[string]string{"id": id, "url": p.URL, "opened": "yes"}, nil
	}))
	// Waits for the browser to come back, then keeps the session and signs in.
	h("GET /api/hearth/vord/wait", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		s.mu.Lock()
		vp := s.vordPend[id]
		s.mu.Unlock()
		if vp == nil {
			fail(w, 400, errors.New("that sign-in is not waiting"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()
		tok, err := vp.p.Wait(ctx, vp.cfg)
		s.mu.Lock()
		delete(s.vordPend, id)
		s.mu.Unlock()
		if err != nil {
			fail(w, 400, err)
			return
		}
		// what was there before is kept until Hearth has answered, so a sign-in Hearth does not know yet leaves nothing behind and never
		// takes a working token or an earlier Vord sign-in with it
		prevTok, _ := s.Eng.Sec.Get(hearthTokenKey)
		prevVord, _ := s.Eng.Sec.Get(hearthVordKey)
		prevCfg := s.Eng.St.Setting(hearthVordCfgKey, "")
		prevURL := s.Eng.St.Setting(hearthURLKey, "")
		restore := func() {
			if len(prevTok) > 0 {
				_ = s.Eng.Sec.Put(hearthTokenKey, prevTok)
			}
			if len(prevVord) > 0 {
				_ = s.Eng.Sec.Put(hearthVordKey, prevVord)
			} else {
				s.Eng.Sec.Delete(hearthVordKey)
			}
			_ = s.Eng.St.SetSetting(hearthVordCfgKey, prevCfg)
			_ = s.Eng.St.SetSetting(hearthURLKey, prevURL)
			s.mu.Lock()
			s.vord = nil
			s.mu.Unlock()
		}
		b, _ := json.Marshal(tok)
		if err := s.Eng.Sec.Put(hearthVordKey, b); err != nil {
			fail(w, 500, err)
			return
		}
		cj, _ := json.Marshal(vp.si)
		_ = s.Eng.St.SetSetting(hearthVordCfgKey, string(cj))
		_ = s.Eng.St.SetSetting(hearthURLKey, vp.url)
		s.Eng.Sec.Delete(hearthTokenKey) // one way of being signed in at a time
		s.mu.Lock()
		s.vord = nil
		s.mu.Unlock()
		c, err := s.hearth()
		if err != nil {
			restore()
			fail(w, 400, err)
			return
		}
		who, err := c.Whoami(r.Context())
		if err != nil {
			restore()
			fail(w, 400, errors.New("Hearth does not know this Vord sign-in yet: sign in to Hearth in a browser once with Vord, then try again"))
			return
		}
		_ = s.Eng.St.SetSetting("hearth_name", who.Name)
		writeJSON(w, map[string]any{"connected": true, "url": c.Base, "name": who.Name, "staff": who.Staff})
	})
	h("POST /api/hearth/vord/cancel", call(s, func(ctx context.Context, in struct {
		ID string `json:"id"`
	}) (any, error) {
		s.mu.Lock()
		vp := s.vordPend[in.ID]
		delete(s.vordPend, in.ID)
		s.mu.Unlock()
		if vp != nil {
			vp.p.Cancel()
		}
		return nil, nil
	}))
}
