// Package mobile is the one surface gomobile binds for the phone and tablet apps. The Kotlin and Swift screens are native; they talk to
// the same core the desktop window does, through its loopback JSON API, so mail accounts, sync, search, rules and sending behave exactly as
// on the desktop. Only plain types cross the boundary.
package mobile

import (
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/patrickryan01/halyard/internal/app"
	"github.com/patrickryan01/halyard/internal/brand"
	"github.com/patrickryan01/halyard/pdftools"
)

// Core is a running Halyard core.
type Core struct {
	a     *app.App
	srv   *http.Server
	ln    net.Listener
	token string
	mu    sync.Mutex
}

var (
	curMu sync.Mutex
	cur   *Core
)

// Start opens the data directory the app owns and serves the core on a loopback port behind a one time token. Calling it twice returns the
// running core. The phone keeps secrets in the app's private storage, so the desktop keyring is off.
func Start(dataDir string) (*Core, error) {
	curMu.Lock()
	defer curMu.Unlock()
	if cur != nil {
		return cur, nil
	}
	if dataDir == "" {
		return nil, errors.New("no data directory")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	if os.Getenv("HOME") == "" { // the phone gives an app no home: the core keeps its trash, and the folders it suggests, beside its own data
		os.Setenv("HOME", dataDir)
	}
	os.Setenv("HALYARD_NO_KEYRING", "1")
	os.Setenv("HALYARD_NO_MCP_HTTP", "1")
	os.Setenv("HALYARD_NO_BROWSER", "1") // the app opens the sign-in page itself, in a browser tab
	token := app.NewToken()
	a, err := app.StartWith(dataDir, token, nil, false)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		a.Close()
		return nil, err
	}
	c := &Core{a: a, ln: ln, token: token}
	c.srv = &http.Server{Handler: a.API.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = c.srv.Serve(ln) }()
	cur = c
	return c, nil
}

// URL is the base address of the core, such as http://127.0.0.1:40123.
func (c *Core) URL() string { return "http://" + c.ln.Addr().String() }

// Token is the one time token every request carries in the X-Token header.
func (c *Core) Token() string { return c.token }

// Version is the core's version.
func (c *Core) Version() string { return brand.Version }

// SyncNow refreshes every account and returns when it is done.
func (c *Core) SyncNow() { c.a.Engine.SyncAll() }

// Close stops the core and its sync.
func (c *Core) Close() {
	curMu.Lock()
	defer curMu.Unlock()
	_ = c.srv.Close()
	c.a.Close()
	cur = nil
}

// SignPDF stamps the PNG signature image onto a page of the PDF and returns the signed PDF. x, y, w and h are fractions of the page width and
// height measured from the top left; rotation is in degrees.
func SignPDF(pdf []byte, page int, png []byte, x, y, w, h, rotation float64) ([]byte, error) {
	return pdftools.Stamp(pdf, page, png, x, y, w, h, rotation)
}

// PDFBuilder collects scanned pages, in order, and writes them as one PDF.
type PDFBuilder struct{ pages [][]byte }

// NewPDFBuilder starts an empty scan.
func NewPDFBuilder() *PDFBuilder { return &PDFBuilder{} }

// AddPage adds one page, a JPEG or PNG picture. Each page is the size of its picture.
func (b *PDFBuilder) AddPage(img []byte) { b.pages = append(b.pages, append([]byte(nil), img...)) }

// Pages is how many pages were added.
func (b *PDFBuilder) Pages() int { return len(b.pages) }

// Bytes writes the PDF.
func (b *PDFBuilder) Bytes() ([]byte, error) { return pdftools.FromImages(b.pages) }
