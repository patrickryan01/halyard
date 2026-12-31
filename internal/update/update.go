// Package update checks the signed release on GitHub for a newer version and installs it in the background, the way a browser
// does: the new files go on disk and the next launch runs them. Windows installs the signed setup program (hash checked against the
// release, signer checked against Fireball's code signing certificate) from a scheduled task that runs as the system. A Linux box that
// was set up with Halyard's own installer installs the checked package from a systemd timer that runs as root. Arch, EmberRTOS Desktop
// and other distro packages stay with the package manager, and say so.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// API is the release feed; tests point it at their own server.
var API = "https://api.github.com/repos/patrickryan01/halyard/releases/latest"

var HTTP = &http.Client{Timeout: 15 * time.Minute}

// Info is what the check found.
type Info struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Newer     bool   `json:"newer"`
	URL       string `json:"url,omitempty"`    // the installer (Windows) or the package (a Linux box set up by Halyard's installer)
	File      string `json:"file,omitempty"`   // that file's name
	SHA256    string `json:"sha256,omitempty"` // from the release's own .sha256 file or SHA256SUMS
	Auto      bool   `json:"auto"`             // true when this install updates itself in the background
	Notes     string `json:"notes,omitempty"`
	Managed   bool   `json:"managed"` // true when the package manager does updates
	Statement string `json:"statement,omitempty"`
}

// Marker is written by Halyard's Linux installer (install.sh) and holds the package family it used: arch, rpm or deb. A box with no
// marker got Halyard from a distro package, and its package manager does the updates.
var Marker = "/usr/share/halyard/installer"

// Thumbprint is the SHA-1 thumbprint of the Fireball Industries code signing certificate (packaging/windows/trust/halyard-code-signing.pem).
// A Windows installer is run only when it is signed by this certificate.
const Thumbprint = "75EE4A301EE4448B1CA12EF7627DF2C0F66F2995"

// AutoStatement is what the settings page says on a build that updates itself.
const AutoStatement = "Halyard installs updates in the background and switches to the new version the next time you open it."

// ManagerStatement is what the Arch and RPM builds say.
const ManagerStatement = "Updates for this build come from your package manager (pacman -Syu on EmberArch, zypper dup on EmberRTOS Desktop). Halyard does not replace itself."

// MacStatement is what the Mac build says: it has no installer that replaces itself yet, so a new version is a download.
const MacStatement = "To update Halyard on a Mac, download the newest Halyard from the release page and drag it over the old one in Applications. Your mail and settings stay where they are."

var verRe = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// Newer says whether b is a later version than a.
func Newer(a, b string) bool {
	x, y := verRe.FindStringSubmatch(a), verRe.FindStringSubmatch(b)
	if y == nil {
		return false
	}
	if x == nil {
		return true
	}
	for i := 1; i <= 3; i++ {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if q != p {
			return q > p
		}
	}
	return false
}

type release struct {
	Tag    string `json:"tag_name"`
	Body   string `json:"body"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func get(ctx context.Context, url string) ([]byte, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("the release server answered %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 512<<20))
}

// family is the package family the Linux installer used, or "" for a distro package.
func family() string {
	b, err := os.ReadFile(Marker)
	if err != nil {
		return ""
	}
	f := strings.TrimSpace(string(b))
	switch f {
	case "arch", "rpm", "deb":
		return f
	}
	return ""
}

func pkgName(fam, ver string) string {
	switch fam {
	case "arch":
		return "halyard-" + ver + "-1-x86_64.pkg.tar.zst"
	case "rpm":
		return "halyard-" + ver + "-0.x86_64.rpm"
	}
	return "halyard_" + ver + "_amd64.deb"
}

// Check looks for a newer release. goos is runtime.GOOS in the program and a value in tests. Windows and a Linux box set up with
// Halyard's installer update themselves; every other build is told its updates come from the package manager, without a network call.
func Check(ctx context.Context, current, goos string) (Info, error) {
	in := Info{Current: current}
	if goos == "darwin" {
		in.Managed, in.Statement = true, MacStatement
		return in, nil
	}
	fam := ""
	if goos == "linux" {
		fam = family()
	}
	if goos != "windows" && fam == "" {
		in.Managed, in.Statement = true, ManagerStatement
		return in, nil
	}
	in.Auto, in.Statement = true, AutoStatement
	b, err := get(ctx, API)
	if err != nil {
		return in, err
	}
	var r release
	if err := json.Unmarshal(b, &r); err != nil {
		return in, err
	}
	in.Latest, in.Notes = strings.TrimPrefix(r.Tag, "v"), r.Body
	in.Newer = Newer(current, in.Latest)
	if !in.Newer {
		return in, nil
	}
	var file, fileURL, sumURL string
	for _, a := range r.Assets {
		if goos == "windows" {
			switch {
			case strings.HasSuffix(a.Name, "-setup.exe"):
				file, fileURL = a.Name, a.URL
			case strings.HasSuffix(a.Name, "-setup.exe.sha256"):
				sumURL = a.URL
			}
			continue
		}
		switch a.Name {
		case pkgName(fam, in.Latest):
			file, fileURL = a.Name, a.URL
		case "SHA256SUMS":
			sumURL = a.URL
		}
	}
	if fileURL == "" || sumURL == "" {
		in.Newer = false // a release without its file and hash is not offered
		return in, errors.New("the newest release has no installer with a hash yet")
	}
	hb, err := get(ctx, sumURL)
	if err != nil {
		in.Newer = false
		return in, fmt.Errorf("could not read the release hash: %w", err)
	}
	want := ""
	for _, line := range strings.Split(string(hb), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if goos == "windows" || (len(f) >= 2 && strings.TrimPrefix(f[1], "*") == file) {
			want = strings.ToLower(f[0])
			break
		}
	}
	if len(want) != 64 {
		in.Newer = false
		return in, errors.New("the release hash is not valid")
	}
	in.URL, in.File, in.SHA256 = fileURL, file, want
	return in, nil
}

// Download fetches the installer into dir and checks its SHA-256 against the release's hash. A file that does not match
// is deleted and never returned.
func Download(ctx context.Context, in Info, dir string) (string, error) {
	if in.URL == "" || in.SHA256 == "" {
		return "", errors.New("there is nothing to download")
	}
	b, err := get(ctx, in.URL)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != in.SHA256 {
		return "", errors.New("the download does not match the release hash and was discarded")
	}
	name := in.File
	if name == "" {
		name = "halyard-" + in.Latest + "-setup.exe"
	}
	path := filepath.Join(dir, filepath.Base(name))
	if err := os.WriteFile(path, b, 0o700); err != nil {
		return "", err
	}
	return path, nil
}

// Here is Check for the running program.
func Here(ctx context.Context, current string) (Info, error) {
	return Check(ctx, current, runtime.GOOS)
}
