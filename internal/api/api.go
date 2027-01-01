// Package api is the JSON interface between the web UI and the Go core. The
// native window serves it in process; the headless daemon serves it on
// loopback behind a token. The UI never talks to a mail server itself.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"github.com/patrickryan01/halyard/internal/hearthproxy"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/patrickryan01/halyard/internal/discover"
	"github.com/patrickryan01/halyard/internal/engine"
	"github.com/patrickryan01/halyard/internal/hearthfiles"
	"github.com/patrickryan01/halyard/internal/mailtypes"
	mimeb "github.com/patrickryan01/halyard/internal/mime"
	"github.com/patrickryan01/halyard/internal/oauth"
	"github.com/patrickryan01/halyard/internal/platform"
	"github.com/patrickryan01/halyard/internal/plugin"
	"github.com/patrickryan01/halyard/internal/providers/google"
	"github.com/patrickryan01/halyard/internal/providers/imap"
	"github.com/patrickryan01/halyard/internal/providers/microsoft"
	"github.com/patrickryan01/halyard/internal/store"
)

type Server struct {
	// Offline keeps what was opened from Hearth Files and what could not be sent yet (nil leaves both off).
	Offline *hearthfiles.Offline
	// Office opens Documents, Sheets and Slides on files on this computer; nil where the window cannot show an open or save window.
	Office OfficeHost
	// PickFolder shows the computer's own folder chooser and returns what was chosen (empty when closed); nil where the window has none.
	PickFolder func() (string, error)
	Eng        *engine.Engine
	Token      string // empty when served in process to the native window
	Version    string
	UI         http.Handler
	Discover   *discover.Discoverer
	// MCPURL and MCPToken describe the built in MCP server, shown in Settings.
	MCPURL, MCPToken string
	// Via names the connected program or the assistant that queued an outbox message, when one did.
	Via   func(outboxID string) string
	extra []extraRoute

	mu       sync.Mutex
	door     *hearthproxy.Door
	vord     *oauth.Source
	vordPend map[string]*vordPending
	pending  map[string]*pendingAuth
	events   []engine.Event
	evSeq    int
	evCond   *sync.Cond
}

type pendingAuth struct {
	p    *oauth.Pending
	cfg  oauth.Config
	kind string
	done chan authDone
}

type authDone struct {
	acct mailtypes.Account
	err  error
}

func New(e *engine.Engine, version string, ui http.Handler) *Server {
	s := &Server{Eng: e, Version: version, UI: ui, Discover: discover.New(), pending: map[string]*pendingAuth{}}
	s.evCond = sync.NewCond(&s.mu)
	ch, _ := e.Subscribe()
	go func() {
		for ev := range ch {
			s.mu.Lock()
			s.evSeq++
			s.events = append(s.events, ev)
			if len(s.events) > 200 {
				s.events = s.events[len(s.events)-200:]
			}
			s.mu.Unlock()
			s.evCond.Broadcast()
		}
	}()
	return s
}

// Events returns a feed for the native shell, which raises desktop
// notifications from it.
func (s *Server) OnEvent(f func(engine.Event)) {
	ch, _ := s.Eng.Subscribe()
	go func() {
		for ev := range ch {
			f(ev)
		}
	}()
}

type extraRoute struct {
	pattern string
	fn      func(http.ResponseWriter, *http.Request)
}

// Mount adds a route to the app's own web API, behind the same sign-in as the rest of it. It is how the connections and the assistant add
// their routes without this package having to import them. Call it before Handler.
func (s *Server) Mount(pattern string, fn func(http.ResponseWriter, *http.Request)) {
	s.extra = append(s.extra, extraRoute{pattern, fn})
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	h := func(path string, f func(http.ResponseWriter, *http.Request)) { mux.HandleFunc(path, s.guard(f)) }
	h("GET /api/state", s.state)
	h("POST /api/discover", s.discoverAcct)
	h("POST /api/accounts/password", s.addPassword)
	h("POST /api/accounts/oauth/start", s.oauthStart)
	h("GET /api/accounts/oauth/wait", s.oauthWait)
	h("POST /api/accounts/oauth/cancel", s.oauthCancel)
	h("POST /api/accounts/update", s.updateAccount)
	h("POST /api/accounts/remove", s.removeAccount)
	h("POST /api/accounts/reauth", s.reauth)
	h("POST /api/accounts/signout", s.signOut)
	h("GET /api/threads", s.threads)
	h("GET /api/threads/count", s.threadCount)
	h("GET /api/thread", s.thread)
	h("POST /api/act", s.act)
	h("POST /api/snooze", s.snooze)
	h("POST /api/folders/create", s.createFolder)
	h("GET /api/drafts", s.drafts)
	h("POST /api/drafts", s.saveDraft)
	h("POST /api/drafts/discard", s.deleteDraft)
	h("GET /api/drafts/open", s.openDraft)
	h("POST /api/send", s.send)
	h("POST /api/undo", s.undo)
	h("POST /api/outbox/retry", s.retry)
	h("GET /api/outbox", s.outbox)
	h("GET /api/attachment", s.attachment)
	h("GET /api/contacts", s.contacts)
	h("POST /api/settings", s.settings)
	h("GET /api/events", s.eventsPoll)
	h("POST /api/sync", func(w http.ResponseWriter, r *http.Request) {
		s.Eng.SyncAll()
		writeJSON(w, s.Eng.SyncStatus())
	})
	h("GET /api/syncstatus", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.Eng.SyncStatus()) })
	h("POST /api/open", s.open)
	h("GET /api/mcp", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"enabled": s.MCPURL != "", "url": s.MCPURL, "token": s.MCPToken})
	})
	for _, x := range s.extra {
		h(x.pattern, x.fn)
	}
	s.features(h)
	s.hearthRoutes(h)
	s.vordRoutes(h)
	s.officeRoutes(h)
	s.calendarRoutes(h)
	s.reminderRoutes(h)
	s.calSyncRoutes(h)
	s.localFileRoutes(h)
	s.defaultAppRoutes(h)
	s.aboutRoutes(h)
	if s.UI != nil {
		mux.Handle("/", s.UI)
	}
	return mux
}

// guard checks the token (daemon mode) and that the request really is for
// loopback, which blocks DNS rebinding from a web page.
func (s *Server) guard(f func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Token != "" {
			host, _, _ := net.SplitHostPort(r.Host)
			if host != "127.0.0.1" && host != "localhost" {
				http.Error(w, "bad host", http.StatusForbidden)
				return
			}
			t := r.Header.Get("X-Token")
			if t == "" {
				t = r.URL.Query().Get("token")
			}
			if subtle.ConstantTimeCompare([]byte(t), []byte(s.Token)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		f(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func decodeBody(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(v)
}

// ---- state ----

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	accts, _ := s.Eng.St.Accounts()
	folders, _ := s.Eng.St.Folders("")
	if folders == nil {
		folders = []mailtypes.Folder{}
	}
	if accts == nil {
		accts = []mailtypes.Account{}
	}
	st := s.Eng.St
	writeJSON(w, map[string]any{
		"version":  s.Version,
		"accounts": accts,
		"folders":  folders,
		"kinds":    plugin.Kinds(),
		"outbox":   outboxList(st, s.Via),
		"settings": map[string]string{
			"theme":               st.Setting("theme", "auto"),
			"density":             st.Setting("density", "comfortable"),
			"loadImages":          st.Setting("loadImages", "false"),
			"notifications":       st.Setting("notifications", "true"),
			"undoSeconds":         st.Setting("undoSeconds", "10"),
			"language":            st.Setting("language", "auto"),
			"shortcuts":           st.Setting("shortcuts", "{}"),
			"receipts":            st.Setting("receipts", "ask"),
			"tray":                st.Setting("tray", "true"),
			"startMinimized":      st.Setting("startMinimized", "false"),
			"conversations":       st.Setting("conversations", "true"),
			"defaultProtect":      st.Setting("defaultProtect", "pgp"),
			"signAll":             st.Setting("signAll", "false"),
			"encryptWhenPossible": st.Setting("encryptWhenPossible", "false"),
			"spellcheck":          st.Setting("spellcheck", "true"),
			"notifySound":         st.Setting("notifySound", "false"),
			"composeFormat":       st.Setting("composeFormat", "html"),
			"archiveAfterReply":   st.Setting("archiveAfterReply", "false"),
			"sideOpen":            st.Setting("sideOpen", ""),
			"chatHidden":          st.Setting("chatHidden", "false"),
			// on by default: the window offers to make Halyard the default app for office files and PDFs, and the person confirms
			"defaultApp":      st.Setting("defaultApp", "true"),
			"defaultAppAsked": st.Setting("defaultAppAsked", "false"),
		},
		"oauth": map[string]bool{
			"google":    google.OAuthConfig(nil).ClientID != "" || st.Setting("oauth_google_client_id", "") != "",
			"microsoft": microsoft.OAuthConfig(nil).ClientID != "" || st.Setting("oauth_microsoft_client_id", "") != "",
		},
		// the sign-in apps this person saved; the secret itself never leaves the core
		"signInApps": map[string]map[string]any{
			"google":    {"clientId": st.Setting("oauth_google_client_id", ""), "hasSecret": st.Setting("oauth_google_client_secret", "") != "", "ports": st.Setting("oauth_google_ports", "")},
			"microsoft": {"clientId": st.Setting("oauth_microsoft_client_id", ""), "tenant": st.Setting("oauth_microsoft_tenant", ""), "ports": st.Setting("oauth_microsoft_ports", "")},
		},
	})
}

func outboxList(st *store.Store, via func(string) string) []map[string]any {
	items, _ := st.Outbox()
	out := []map[string]any{}
	for _, it := range items {
		m := map[string]any{"id": it.ID, "accountId": it.AccountID, "subject": it.Subject, "state": it.State, "error": it.Error, "sendAt": it.SendAt.UnixMilli()}
		if via != nil {
			if v := via(it.ID); v != "" {
				m["via"] = v
			}
		}
		out = append(out, m)
	}
	return out
}

func (s *Server) outbox(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, outboxList(s.Eng.St, s.Via))
}

// ---- accounts ----

func (s *Server) discoverAcct(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	res, err := s.Discover.Find(ctx, in.Email)
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, res)
}

// PasswordIn is the form for a password account.
type PasswordIn struct {
	Kind          string `json:"kind"` // imap, pop3 or jmap
	POP3Host      string `json:"pop3Host,omitempty"`
	POP3Port      int    `json:"pop3Port,omitempty"`
	POP3Security  string `json:"pop3Security,omitempty"`
	LeaveOnServer *bool  `json:"leaveOnServer,omitempty"`
	Email         string `json:"email"`
	Name          string `json:"name,omitempty"`
	Username      string `json:"username,omitempty"`
	Password      string `json:"password"`
	IMAPHost      string `json:"imapHost,omitempty"`
	IMAPPort      int    `json:"imapPort,omitempty"`
	IMAPSecurity  string `json:"imapSecurity,omitempty"`
	SMTPHost      string `json:"smtpHost,omitempty"`
	SMTPPort      int    `json:"smtpPort,omitempty"`
	SMTPSecurity  string `json:"smtpSecurity,omitempty"`
	JMAPURL       string `json:"jmapUrl,omitempty"`
	SkipVerify    bool   `json:"skipVerify,omitempty"`
}

func (s *Server) addPassword(w http.ResponseWriter, r *http.Request) {
	var in PasswordIn
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	acct, err := s.AddPassword(ctx, in)
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, acct)
}

// AddPassword adds an IMAP or JMAP account that signs in with a password.
func (s *Server) AddPassword(ctx context.Context, in PasswordIn) (mailtypes.Account, error) {
	if in.Email == "" || in.Password == "" {
		return mailtypes.Account{}, fmt.Errorf("email and password are required")
	}
	set := map[string]string{}
	if in.Username != "" {
		set["username"] = in.Username
	}
	if in.SkipVerify {
		set["insecure_skip_verify"] = "true"
	}
	a := mailtypes.Account{Kind: in.Kind, Email: in.Email, Name: in.Name, Settings: set}
	switch in.Kind {
	case mailtypes.KindJMAP:
		if in.JMAPURL == "" {
			return a, fmt.Errorf("server address is required")
		}
		set["jmap_url"] = in.JMAPURL
	case mailtypes.KindPOP3:
		if in.POP3Host == "" {
			return a, fmt.Errorf("server address is required")
		}
		set["pop3_host"], set["pop3_security"] = in.POP3Host, orDef(in.POP3Security, "ssl")
		if in.POP3Port > 0 {
			set["pop3_port"] = strconv.Itoa(in.POP3Port)
		}
		if in.LeaveOnServer != nil && !*in.LeaveOnServer {
			set["leave_on_server"] = "false"
		}
		set[imap.SSMTPHost] = orDef(in.SMTPHost, in.POP3Host)
		set[imap.SSMTPSec] = orDef(in.SMTPSecurity, "starttls")
		if in.SMTPPort > 0 {
			set[imap.SSMTPPort] = strconv.Itoa(in.SMTPPort)
		}
	default:
		a.Kind = mailtypes.KindIMAP
		if in.IMAPHost == "" {
			return a, fmt.Errorf("server address is required")
		}
		set[imap.SHost], set[imap.SSecurity] = in.IMAPHost, orDef(in.IMAPSecurity, "ssl")
		if in.IMAPPort > 0 {
			set[imap.SPort] = strconv.Itoa(in.IMAPPort)
		}
		set[imap.SSMTPHost] = orDef(in.SMTPHost, in.IMAPHost)
		set[imap.SSMTPSec] = orDef(in.SMTPSecurity, "starttls")
		if in.SMTPPort > 0 {
			set[imap.SSMTPPort] = strconv.Itoa(in.SMTPPort)
		}
	}
	return s.Eng.AddAccount(ctx, a, []byte(in.Password))
}

func orDef(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind         string `json:"kind"`
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
		Tenant       string `json:"tenant"`
	}
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	id, u, err := s.StartOAuth(in.Kind, in.ClientID, in.ClientSecret, in.Tenant, true)
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, map[string]string{"id": id, "url": u})
}

// StartOAuth begins a browser sign-in for a Google or Microsoft account. It
// returns an ID to wait on and the sign-in URL; openBrowser opens it for the person.
func (s *Server) StartOAuth(kind, clientID, clientSecret, tenant string, openBrowser bool) (string, string, error) {
	return s.startOAuth(kind, clientID, clientSecret, tenant, openBrowser, "")
}

// startOAuth is StartOAuth for a new account, or, with reauth set to an account ID, for signing in again to that account: the new token
// replaces the saved one and the account keeps its mail and settings.
func (s *Server) startOAuth(kind, clientID, clientSecret, tenant string, openBrowser bool, reauth string) (string, string, error) {
	set := map[string]string{}
	// what the person typed wins; otherwise the sign-in app saved under Settings; otherwise the one this build carries
	st := s.Eng.St
	if clientID == "" {
		clientID, clientSecret = st.Setting("oauth_"+kind+"_client_id", ""), st.Setting("oauth_"+kind+"_client_secret", "")
	}
	if tenant == "" {
		tenant = st.Setting("oauth_"+kind+"_tenant", "")
	}
	if clientID != "" {
		set["client_id"], set["client_secret"] = clientID, clientSecret
	}
	if tenant != "" {
		set["tenant"] = tenant
	}
	if p := st.Setting("oauth_"+kind+"_ports", ""); p != "" {
		set["ports"] = p
	}
	var cfg oauth.Config
	switch kind {
	case mailtypes.KindGoogle:
		cfg = google.OAuthConfig(set)
	case mailtypes.KindMicrosoft:
		cfg = microsoft.OAuthConfig(set)
	default:
		return "", "", fmt.Errorf("unknown provider")
	}
	if cfg.ClientID == "" {
		return "", "", fmt.Errorf("this build has no %s sign-in registered; enter a client ID under Advanced", kind)
	}
	p, err := oauth.Start(cfg)
	if err != nil {
		return "", "", err
	}
	id := fmt.Sprint(time.Now().UnixNano())
	pa := &pendingAuth{p: p, cfg: cfg, kind: kind, done: make(chan authDone, 1)}
	s.mu.Lock()
	s.pending[id] = pa
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		tok, err := p.Wait(ctx, cfg)
		if err != nil {
			pa.done <- authDone{err: err}
			return
		}
		b, _ := json.Marshal(tok)
		if reauth != "" {
			acct, err := s.Eng.SignInAgain(ctx, reauth, b)
			pa.done <- authDone{acct: acct, err: err}
			return
		}
		acct, err := s.Eng.AddAccount(ctx, mailtypes.Account{Kind: kind, Settings: set}, b)
		pa.done <- authDone{acct: acct, err: err}
	}()
	if openBrowser {
		_ = platform.OpenURL(p.URL)
	}
	return id, p.URL, nil
}

// WaitOAuth waits up to d for a sign-in to finish. pending is true when it has not.
func (s *Server) WaitOAuth(ctx context.Context, id string, d time.Duration) (acct mailtypes.Account, pending bool, err error) {
	s.mu.Lock()
	pa := s.pending[id]
	s.mu.Unlock()
	if pa == nil {
		return acct, false, fmt.Errorf("no sign-in in progress")
	}
	select {
	case r := <-pa.done:
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return r.acct, false, r.err
	case <-time.After(d):
		return acct, true, nil
	case <-ctx.Done():
		return acct, true, ctx.Err()
	}
}

func (s *Server) oauthWait(w http.ResponseWriter, r *http.Request) {
	acct, pending, err := s.WaitOAuth(r.Context(), r.URL.Query().Get("id"), 25*time.Second)
	if err != nil {
		fail(w, 400, err)
		return
	}
	if pending {
		writeJSON(w, map[string]bool{"pending": true})
		return
	}
	writeJSON(w, acct)
}

func (s *Server) oauthCancel(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s.mu.Lock()
	pa := s.pending[id]
	delete(s.pending, id)
	s.mu.Unlock()
	if pa != nil {
		pa.p.Cancel()
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) updateAccount(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Name, Signature, Color string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	a, err := s.Eng.St.Account(in.ID)
	if err != nil {
		fail(w, 404, err)
		return
	}
	a.Name, a.Signature = in.Name, in.Signature
	if in.Color != "" {
		a.Color = in.Color
	}
	if err := s.Eng.St.PutAccount(a); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, a)
}

// reauth signs in again to an account whose saved sign-in stopped working. Google and Microsoft accounts start the browser sign-in
// (the page then waits on accounts/oauth/wait as for a new account); an IMAP, JMAP or POP3 account takes the new password in the body.
func (s *Server) reauth(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Password string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	a, err := s.Eng.St.Account(in.ID)
	if err != nil {
		fail(w, 404, fmt.Errorf("no such account"))
		return
	}
	switch a.Kind {
	case mailtypes.KindGoogle, mailtypes.KindMicrosoft:
		// the sign-in app this account was added with: its own client when it carried one, else the saved or built-in one
		id, u, err := s.startOAuth(a.Kind, a.Settings["client_id"], a.Settings["client_secret"], a.Settings["tenant"], true, a.ID)
		if err != nil {
			fail(w, 400, err)
			return
		}
		writeJSON(w, map[string]any{"oauth": true, "id": id, "url": u})
	default:
		if in.Password == "" {
			fail(w, 400, fmt.Errorf("type the password for %s", a.Email))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		acct, err := s.Eng.SignInAgain(ctx, a.ID, []byte(in.Password))
		if err != nil {
			fail(w, 400, err)
			return
		}
		writeJSON(w, map[string]any{"oauth": false, "account": acct})
	}
}

// signOut forgets an account's saved sign-in and keeps its mail on this computer.
func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.Eng.SignOut(in.ID); err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) removeAccount(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.Eng.RemoveAccount(in.ID); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// ---- mail ----

// listQuery reads the folder, search and paging parameters the list and its count share.
func listQuery(r *http.Request) store.ListQuery {
	q := r.URL.Query()
	off, _ := strconv.Atoi(q.Get("offset"))
	lim, _ := strconv.Atoi(q.Get("limit"))
	lq := store.ListQuery{AccountID: q.Get("account"), Folder: q.Get("folder"), Text: q.Get("q"), Unread: q.Get("unread") == "1", Flat: q.Get("flat") == "1", Offset: off, Limit: lim}
	// operators the FTS table cannot answer
	lq.Text, lq.Unread, lq.HasAttach, lq.Starred = stripOps(lq.Text, lq.Unread)
	return lq
}

func (s *Server) threads(w http.ResponseWriter, r *http.Request) {
	th, err := s.Eng.St.ListThreads(listQuery(r))
	if err != nil {
		fail(w, 500, err)
		return
	}
	if th == nil {
		th = []mailtypes.Thread{}
	}
	writeJSON(w, th)
}

// threadCount says how many conversations the list holds in all, so the window can show "page 3 of 124".
func (s *Server) threadCount(w http.ResponseWriter, r *http.Request) {
	n, err := s.Eng.St.CountThreads(listQuery(r))
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, map[string]int{"total": n, "pageSize": store.PageSize})
}

func stripOps(text string, unread bool) (string, bool, bool, bool) {
	var keep []string
	var att, star bool
	for _, w := range strings.Fields(text) {
		switch strings.ToLower(w) {
		case "is:unread":
			unread = true
		case "has:attachment":
			att = true
		case "is:starred":
			star = true
		default:
			keep = append(keep, w)
		}
	}
	return strings.Join(keep, " "), unread, att, star
}

func (s *Server) thread(w http.ResponseWriter, r *http.Request) {
	ms, err := s.Eng.St.Thread(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, 500, err)
		return
	}
	if ms == nil {
		ms = []mailtypes.Message{}
	}
	writeJSON(w, ms)
}

type actIn struct {
	Kind      string   `json:"kind"`
	ThreadIDs []string `json:"threadIds"`
	FolderID  string   `json:"folderId"`
	AccountID string   `json:"accountId"`
}

// act applies an action to whole conversations: every message in each thread.
func (s *Server) act(w http.ResponseWriter, r *http.Request) {
	var in actIn
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.Eng.ActThreads(in.Kind, in.ThreadIDs, in.FolderID, in.AccountID); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) snooze(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ThreadIDs []string `json:"threadIds"`
		Until     int64    `json:"until"` // unix seconds, 0 clears
	}
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	for _, t := range in.ThreadIDs {
		var err error
		if in.Until == 0 {
			err = s.Eng.St.Unsnooze(t)
		} else {
			err = s.Eng.St.Snooze(t, time.Unix(in.Until, 0))
		}
		if err != nil {
			fail(w, 500, err)
			return
		}
	}
	writeJSON(w, map[string]bool{"ok": true})
}

type sendIn struct {
	AccountID  string `json:"accountId"`
	To         string `json:"to"`
	Cc         string `json:"cc"`
	Bcc        string `json:"bcc"`
	Subject    string `json:"subject"`
	BodyText   string `json:"bodyText"`
	BodyHTML   string `json:"bodyHtml"`
	InReplyTo  string `json:"inReplyTo"`
	References string `json:"references"`
	ThreadHint string `json:"threadHint"`
	From       string `json:"from"`    // the identity to send as; empty means the account's own address
	Receipt    bool   `json:"receipt"` // ask for a read receipt
	SendAt     string `json:"sendAt"`  // RFC 3339; empty sends after the undo window
	Protect    string `json:"protect"` // pgp or smime
	Sign       bool   `json:"sign"`
	Encrypt    bool   `json:"encrypt"`
}

// send takes a multipart form: a "json" field and any number of "file" parts.
func (s *Server) send(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		fail(w, 400, err)
		return
	}
	var in sendIn
	if err := json.Unmarshal([]byte(r.FormValue("json")), &in); err != nil {
		fail(w, 400, err)
		return
	}
	o := mailtypes.Outgoing{AccountID: in.AccountID, To: mimeb.ParseList(in.To), Cc: mimeb.ParseList(in.Cc), Bcc: mimeb.ParseList(in.Bcc), Subject: in.Subject,
		BodyText: in.BodyText, BodyHTML: in.BodyHTML, InReplyTo: in.InReplyTo, References: strings.Fields(in.References), ThreadHint: in.ThreadHint,
		ReceiptRequested: in.Receipt, Protect: in.Protect, Sign: in.Sign, Encrypt: in.Encrypt}
	if in.From != "" {
		if a, ok := mimeb.ParseAddress(in.From); ok {
			o.From = a
		}
	}
	if r.MultipartForm != nil {
		for _, fh := range r.MultipartForm.File["file"] {
			f, err := fh.Open()
			if err != nil {
				fail(w, 400, err)
				return
			}
			b, err := io.ReadAll(f)
			f.Close()
			if err != nil {
				fail(w, 400, err)
				return
			}
			o.Attachments = append(o.Attachments, mailtypes.OutAttachment{Filename: fh.Filename, ContentType: fh.Header.Get("Content-Type"), Data: b})
		}
	}
	if n, err := strconv.Atoi(s.Eng.St.Setting("undoSeconds", "10")); err == nil && n >= 0 && n <= 30 {
		s.Eng.UndoDelay = time.Duration(n) * time.Second
	}
	if in.SendAt != "" {
		at, err := time.Parse(time.RFC3339, in.SendAt)
		if err != nil {
			fail(w, 400, fmt.Errorf("the send time is not valid"))
			return
		}
		id, err := s.Eng.SendAt(o, at)
		if err != nil {
			fail(w, 400, err)
			return
		}
		writeJSON(w, map[string]any{"id": id, "scheduled": at.UnixMilli()})
		return
	}
	id, err := s.Eng.Send(o)
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, map[string]any{"id": id, "undoMs": s.Eng.UndoDelay.Milliseconds()})
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	ok, err := s.Eng.Undo(in.ID)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, map[string]bool{"undone": ok})
}

func (s *Server) retry(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.Eng.RetryOutbox(in.ID); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) attachment(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	b, ct, err := s.Eng.Attachment(r.Context(), q.Get("account"), q.Get("msg"), q.Get("att"))
	if err != nil {
		fail(w, 502, err)
		return
	}
	name := q.Get("name")
	if q.Get("ct") != "" {
		ct = q.Get("ct")
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	disp := "attachment"
	if q.Get("inline") == "1" && (strings.HasPrefix(ct, "image/") || ct == "application/pdf") {
		disp = "inline"
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(b)
}

func (s *Server) contacts(w http.ResponseWriter, r *http.Request) {
	cs := s.Eng.Contacts(r.Context(), r.URL.Query().Get("q"))
	if cs == nil {
		cs = []mailtypes.Contact{}
	}
	writeJSON(w, cs)
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	allowed := map[string]bool{"theme": true, "density": true, "loadImages": true, "notifications": true, "undoSeconds": true,
		"oauth_google_client_id": true, "oauth_google_client_secret": true, "oauth_google_ports": true,
		"oauth_microsoft_client_id": true, "oauth_microsoft_tenant": true, "oauth_microsoft_ports": true,
		"language": true, "shortcuts": true, "receipts": true, "tray": true, "startMinimized": true, "conversations": true, "defaultProtect": true,
		"signAll": true, "encryptWhenPossible": true, "spellcheck": true, "notifySound": true, "composeFormat": true, "archiveAfterReply": true, "defaultApp": true, "defaultAppAsked": true, "sideOpen": true, "chatHidden": true}
	for k, v := range in {
		if !allowed[k] {
			continue
		}
		if err := s.Eng.St.SetSetting(k, v); err != nil {
			fail(w, 500, err)
			return
		}
	}
	s.Eng.Emit(engine.Event{Type: "settings"})
	writeJSON(w, map[string]bool{"ok": true})
}

// eventsPoll long polls: it returns events after ?since, or an empty list
// after 25 seconds. Long polling works through any transport, including the
// native window's in-process one.
func (s *Server) eventsPoll(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.Atoi(r.URL.Query().Get("since"))
	deadline := time.Now().Add(25 * time.Second)
	s.mu.Lock()
	defer s.mu.Unlock()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-r.Context().Done():
			s.evCond.Broadcast()
		case <-stop:
		case <-time.After(time.Until(deadline)):
			s.evCond.Broadcast()
		}
	}()
	for s.evSeq <= since && time.Now().Before(deadline) && r.Context().Err() == nil {
		s.evCond.Wait()
	}
	out := []engine.Event{}
	if s.evSeq > since {
		n := s.evSeq - since
		if n > len(s.events) {
			n = len(s.events)
		}
		out = append(out, s.events[len(s.events)-n:]...)
	}
	writeJSON(w, map[string]any{"seq": s.evSeq, "events": out})
}

// open hands a link to the system browser: the message viewer cannot navigate
// away from the app, so link clicks come here. Only http, https and mailto.
func (s *Server) open(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	u, err := url.Parse(in.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		fail(w, 400, fmt.Errorf("only web and mail links can be opened"))
		return
	}
	if err := platform.OpenURL(in.URL); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) createFolder(w http.ResponseWriter, r *http.Request) {
	var in struct{ AccountID, Name string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	id, err := s.Eng.CreateFolder(r.Context(), in.AccountID, in.Name)
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

func (s *Server) drafts(w http.ResponseWriter, r *http.Request) {
	ds, err := s.Eng.St.Drafts()
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, ds)
}

func (s *Server) saveDraft(w http.ResponseWriter, r *http.Request) {
	var d engine.DraftData
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&d); err != nil {
		fail(w, 400, err)
		return
	}
	id, err := s.Eng.SaveDraft(d)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

func (s *Server) deleteDraft(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	if err := decodeBody(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.Eng.DiscardDraft(in.ID); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// openDraft turns a message from a provider's Drafts folder into an editable draft.
func (s *Server) openDraft(w http.ResponseWriter, r *http.Request) {
	d, err := s.Eng.OpenProviderDraft(r.Context(), r.URL.Query().Get("message"))
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, d)
}
