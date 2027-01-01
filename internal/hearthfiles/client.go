// Package hearthfiles reads and writes Hearth Files over Hearth's own token API: the folder tree, the files in a folder with their
// author, a PDF's bytes, a PDF saved back, a file moved, renamed or archived. There is no sync folder and no daemon: one copy of every
// file lives in Hearth, and this is only the door to it.
package hearthfiles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to one Hearth with one person's API token.
type Client struct {
	Base  string // https://hearth.example.com
	Token string
	HTTP  *http.Client
}

// Space is a department or a folder inside one.
type Space struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Depth     int    `json:"depth"`
	ParentID  string `json:"parent_id"`
	Documents int    `json:"documents"`
}

// File is one row of the Files list.
type File struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"` // doc, sheet, deck or pdf
	Title     string    `json:"title"`
	SpaceID   string    `json:"space_id"`
	OwnerID   string    `json:"owner_id"`
	Author    string    `json:"author"`
	Size      int64     `json:"size"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedAt time.Time `json:"created_at"`
	Body      string    `json:"body,omitempty"`
}

// Who is the signed-in person.
type Who struct {
	PrincipalID string `json:"principal_id"`
	Name        string `json:"name"`
	OrgID       string `json:"org_id"`
	// Staff is true for a person who signs in to Hearth with a Fireball address.
	Staff bool `json:"staff"`
}

// Unified is Hearth's one search across its own apps and the company's others (Thoth, EmberOps, University), as the person: the groups of
// results, in the order Hearth answers them.
type UnifiedGroup struct {
	Key    string        `json:"key"`
	Label  string        `json:"label"`
	System string        `json:"system"`
	Items  []UnifiedItem `json:"items"`
}

// UnifiedItem is one result. Title and Snippet are escaped text with the matching words in <mark>.
type UnifiedItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Snippet  string `json:"snippet,omitempty"`
	Meta     string `json:"meta,omitempty"`
	Href     string `json:"href"`
	External bool   `json:"external,omitempty"`
	App      string `json:"app,omitempty"`
	Type     string `json:"type,omitempty"`
}

// Unified runs Hearth's unified search.
func (c *Client) Unified(ctx context.Context, q string) ([]UnifiedGroup, error) {
	var out struct {
		Events []struct {
			Groups []UnifiedGroup `json:"groups"`
		} `json:"events"`
	}
	if err := c.getJSON(ctx, "/search/unified?q="+url.QueryEscape(q), &out); err != nil {
		return nil, err
	}
	var all []UnifiedGroup
	for _, e := range out.Events {
		all = append(all, e.Groups...)
	}
	return all, nil
}

// ErrUnreachable is a Hearth that did not answer (no network, or the server was down). Work done while it is true is kept and sent later.
var ErrUnreachable = errors.New("Hearth is not reachable")

// IsUnreachable says whether an error is the kind that goes away by itself.
func IsUnreachable(err error) bool { return errors.Is(err, ErrUnreachable) }

// ErrNotFound is a missing file, or one the person may not open (Hearth answers both the same way).
var ErrNotFound = errors.New("that file is not in Hearth, or you may not open it")

func New(base, token string) (*Client, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("the Hearth address looks like https://hearth.example.com")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("paste a Hearth token (Account, API tokens, Connect Halyard in Hearth)")
	}
	return &Client{Base: base, Token: strings.TrimSpace(token), HTTP: &http.Client{Timeout: 5 * time.Minute}}, nil
}

func (c *Client) do(ctx context.Context, method, path, ctype string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	return res, nil
}

func fail(res *http.Response) error {
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(b, &e)
	switch {
	case res.StatusCode == http.StatusBadGateway || res.StatusCode == http.StatusServiceUnavailable || res.StatusCode == http.StatusGatewayTimeout:
		return ErrUnreachable
	case res.StatusCode == http.StatusUnauthorized:
		return errors.New("Hearth did not accept the token; make a new one in Hearth")
	case res.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case e.Error != "":
		return errors.New(e.Error)
	}
	return fmt.Errorf("Hearth answered %d", res.StatusCode)
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	res, err := c.do(ctx, "GET", path, "", nil)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fail(res)
	}
	defer res.Body.Close()
	return json.NewDecoder(res.Body).Decode(out)
}

func (c *Client) sendJSON(ctx context.Context, method, path string, in, out any) error {
	b, _ := json.Marshal(in)
	res, err := c.do(ctx, method, path, "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fail(res)
	}
	defer res.Body.Close()
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

// Whoami checks the token and says whose it is.
func (c *Client) Whoami(ctx context.Context) (Who, error) {
	var w Who
	err := c.getJSON(ctx, "/api/v1/whoami", &w)
	return w, err
}

// Spaces is the whole folder tree the person may see: departments at the top, folders below.
func (c *Client) Spaces(ctx context.Context) ([]Space, error) {
	var out struct {
		Spaces []Space `json:"spaces"`
	}
	if err := c.getJSON(ctx, "/api/v1/spaces", &out); err != nil {
		return nil, err
	}
	return out.Spaces, nil
}

// List is the files filed directly in a folder ("" is all of them), newest first. kind narrows it (doc, sheet, deck, pdf).
func (c *Client) List(ctx context.Context, space, kind string) ([]File, error) {
	q := url.Values{"limit": {"200"}}
	if space != "" {
		q.Set("space_id", space)
	}
	if kind != "" {
		q.Set("kind", kind)
	}
	var out struct {
		Documents []File `json:"documents"`
	}
	if err := c.getJSON(ctx, "/api/v1/documents?"+q.Encode(), &out); err != nil {
		return nil, err
	}
	var keep []File
	for _, f := range out.Documents {
		if f.Kind == "doc" || f.Kind == "sheet" || f.Kind == "deck" || f.Kind == "pdf" {
			keep = append(keep, f)
		}
	}
	return keep, nil
}

// Attached is a stored file seen through what it hangs on (a task, a work order, a page, a report), with who put it there.
type Attached struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	Author      string    `json:"author"`
	CreatedAt   time.Time `json:"created_at"`
	SpaceID     string    `json:"space_id"`
	Parent      struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Kind  string `json:"kind"`
	} `json:"parent"`
}

// ListAttached is every stored file the person may see, each with its author and what it is attached to. A Hearth that is older than
// the route answers not found, and that is an empty list, not an error: those files are simply not offered.
func (c *Client) ListAttached(ctx context.Context) ([]Attached, error) {
	var out struct {
		Files []Attached `json:"files"`
	}
	if err := c.getJSON(ctx, "/api/v1/files/attached", &out); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return out.Files, nil
}

// Attachment is the bytes of one attached file and the type Hearth says it is, read through the document it hangs on.
func (c *Client) Attachment(ctx context.Context, doc, file string) ([]byte, string, error) {
	res, err := c.do(ctx, "GET", "/api/v1/documents/"+url.PathEscape(doc)+"/attachments/"+url.PathEscape(file), "", nil)
	if err != nil {
		return nil, "", err
	}
	if res.StatusCode != http.StatusOK {
		return nil, "", fail(res)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return b, res.Header.Get("Content-Type"), err
}

// Get is one file with its text (a Document, Sheet or Slides deck holds its content in Body).
func (c *Client) Get(ctx context.Context, id string) (File, error) {
	var f File
	err := c.getJSON(ctx, "/api/v1/documents/"+url.PathEscape(id), &f)
	return f, err
}

// Download is a PDF's bytes.
func (c *Client) Download(ctx context.Context, id string) ([]byte, error) {
	res, err := c.do(ctx, "GET", "/api/v1/documents/"+url.PathEscape(id)+"/file", "", nil)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fail(res)
	}
	defer res.Body.Close()
	return io.ReadAll(res.Body)
}

// Upload files a PDF in a folder ("" is outside every folder) and returns the new file.
func (c *Client) Upload(ctx context.Context, space, title, filename string, data []byte) (File, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", filename)
	_, _ = fw.Write(data)
	if title != "" {
		_ = mw.WriteField("title", title)
	}
	if space != "" {
		_ = mw.WriteField("space_id", space)
	}
	_ = mw.Close()
	res, err := c.do(ctx, "POST", "/api/v1/files", mw.FormDataContentType(), &buf)
	if err != nil {
		return File{}, err
	}
	if res.StatusCode != http.StatusCreated {
		return File{}, fail(res)
	}
	defer res.Body.Close()
	var f File
	err = json.NewDecoder(res.Body).Decode(&f)
	return f, err
}

// Save puts a PDF's new bytes back on the file it came from.
func (c *Client) Save(ctx context.Context, id, filename string, data []byte) error {
	q := ""
	if filename != "" {
		q = "?name=" + url.QueryEscape(filename)
	}
	res, err := c.do(ctx, "PUT", "/api/v1/documents/"+url.PathEscape(id)+"/file"+q, "application/pdf", bytes.NewReader(data))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fail(res)
	}
	res.Body.Close()
	return nil
}

// SaveText puts new content on a Document, Sheet or Slides deck. version is the one that was opened ("0" takes whatever is there).
func (c *Client) SaveText(ctx context.Context, id, body string, version int64) (File, error) {
	var f File
	err := c.sendJSON(ctx, "PATCH", "/api/v1/documents/"+url.PathEscape(id), map[string]any{"body": body, "version": version}, &f)
	return f, err
}

// Create makes a new Document, Sheet or Slides deck (kind doc, sheet or deck).
func (c *Client) Create(ctx context.Context, kind, title, body, space string) (File, error) {
	in := map[string]any{"kind": kind, "title": title, "body": body}
	if space != "" {
		in["space_id"] = space
	}
	var f File
	err := c.sendJSON(ctx, "POST", "/api/v1/documents", in, &f)
	return f, err
}

// Move files a file in another folder ("" takes it out of every folder).
func (c *Client) Move(ctx context.Context, id, space string) error {
	return c.sendJSON(ctx, "POST", "/api/v1/documents/"+url.PathEscape(id)+"/move", map[string]string{"space_id": space}, nil)
}

// Rename changes a file's title.
func (c *Client) Rename(ctx context.Context, id, title string) error {
	return c.sendJSON(ctx, "PATCH", "/api/v1/documents/"+url.PathEscape(id), map[string]any{"title": title}, nil)
}

// Archive takes a file out of the list; in Hearth, delete means archive and it can be restored there.
func (c *Client) Archive(ctx context.Context, id string) error {
	res, err := c.do(ctx, "DELETE", "/api/v1/documents/"+url.PathEscape(id), "", nil)
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fail(res)
	}
	res.Body.Close()
	return nil
}

// DiscardEmpty asks Hearth to archive a Documents, Sheets or Slides file that has nothing in it and nobody else on it, and says whether it
// did. A file with content, or one Hearth does not know the answer for (an older Hearth), is left as it is.
func (c *Client) DiscardEmpty(ctx context.Context, id string) (bool, error) {
	var out struct {
		Discarded bool `json:"discarded"`
	}
	err := c.sendJSON(ctx, "POST", "/api/v1/documents/"+url.PathEscape(id)+"/discard-empty", struct{}{}, &out)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return out.Discarded, err
}

// Menu is what the right-click menu of one file may offer this person, and what its panels list: who may rename, move and share it, the
// people and folders to pick from, and who it is shared with now. Hearth decides every flag; each action is checked again when it is taken.
type Menu struct {
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Kind    string       `json:"kind"`
	PDF     string       `json:"pdf"`
	Rename  bool         `json:"rename"`
	Move    bool         `json:"move"`
	Share   bool         `json:"share"`
	Space   string       `json:"space"`
	Guests  []MenuGuest  `json:"guests"`
	People  []MenuPerson `json:"people"`
	Spaces  []MenuPerson `json:"spaces"`
	History string       `json:"history"`
}

// MenuPerson is a person or a folder in a menu list.
type MenuPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MenuGuest is somebody a file is shared with.
type MenuGuest struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Level   string `json:"level"`
	Expires string `json:"expires,omitempty"`
}

// Menu asks Hearth what this person may do with one file.
func (c *Client) Menu(ctx context.Context, id string) (Menu, error) {
	var m Menu
	err := c.getJSON(ctx, "/files/menu/"+url.PathEscape(id), &m)
	if m.Guests == nil {
		m.Guests = []MenuGuest{}
	}
	if m.People == nil {
		m.People = []MenuPerson{}
	}
	if m.Spaces == nil {
		m.Spaces = []MenuPerson{}
	}
	return m, err
}

// Share lets a person open the file as a viewer, a commenter or an editor ("view", "comment", "edit"), until the day given (YYYY-MM-DD) or with no end.
func (c *Client) Share(ctx context.Context, id, person, level, until string) error {
	return c.sendJSON(ctx, "POST", "/files/menu/"+url.PathEscape(id)+"/share", map[string]string{"person": person, "level": level, "expires": until}, nil)
}

// Unshare takes a person off the file's guests.
func (c *Client) Unshare(ctx context.Context, id, person string) error {
	return c.sendJSON(ctx, "POST", "/files/menu/"+url.PathEscape(id)+"/unshare", map[string]string{"person": person}, nil)
}

// ErrNoPDF is a file Hearth cannot draw as a PDF from here.
var ErrNoPDF = errors.New("Hearth cannot make a PDF of this one from here. Open it and use File, Download as PDF")

// ExportPDF is a Documents, Sheets or Slides file drawn as a PDF by Hearth. A PDF file is its own bytes.
func (c *Client) ExportPDF(ctx context.Context, kind, id string) ([]byte, error) {
	var path string
	switch kind {
	case "doc":
		path = "/documents/" + url.PathEscape(id) + "/export/pdf"
	case "sheet":
		path = "/sheets/" + url.PathEscape(id) + "/export/pdf"
	case "deck":
		path = "/slides/" + url.PathEscape(id) + "/export/pdf"
	case "pdf":
		return c.Download(ctx, id)
	default:
		return nil, ErrNoPDF
	}
	res, err := c.do(ctx, "GET", path, "", nil)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fail(res)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		return nil, ErrNoPDF
	}
	return b, nil
}

// Zone is the time zone Hearth keeps for a person: the one they chose, or the one their device reported. Set is false until one is known.
type Zone struct {
	Zone    string `json:"zone"`
	Source  string `json:"source"` // device, chosen, or empty
	Set     bool   `json:"set"`
	Company string `json:"company"`
}

// Zone asks Hearth for the person's time zone. An older Hearth without it answers ErrNotFound.
func (c *Client) Zone(ctx context.Context) (Zone, error) {
	var z Zone
	err := c.getJSON(ctx, "/app/zone", &z)
	return z, err
}

// ReportZone tells Hearth which zone this device is in. Hearth keeps it only when the person has no zone yet, and never replaces one they chose.
func (c *Client) ReportZone(ctx context.Context, zone string) error {
	return c.sendJSON(ctx, "POST", "/app/zone", map[string]string{"zone": zone, "source": "device"}, nil)
}
