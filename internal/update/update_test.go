package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.0.0", "1.0.1", true}, {"1.0.9", "1.1.0", true}, {"1.2.0", "1.10.0", true}, {"1.0.0", "1.0.0", false}, {"2.0.0", "1.9.9", false}, {"dev", "1.0.0", true}} {
		if Newer(c.a, c.b) != c.want {
			t.Errorf("%s -> %s: want %v", c.a, c.b, c.want)
		}
	}
}

func feed(t *testing.T, installer []byte, hash string) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":"v1.2.0","body":"notes","assets":[{"name":"halyard-1.2.0-setup.exe","browser_download_url":"%s/exe"},{"name":"halyard-1.2.0-setup.exe.sha256","browser_download_url":"%s/sum"}]}`, srv.URL, srv.URL)
		case "/exe":
			w.Write(installer)
		case "/sum":
			fmt.Fprintf(w, "%s  halyard-1.2.0-setup.exe\n", hash)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The Windows build finds a newer signed release, and the download is kept only if its hash matches the release's.
func TestUpdateCheckVerifiesHash(t *testing.T) {
	exe := []byte("MZ pretend installer")
	sum := sha256.Sum256(exe)
	good := feed(t, exe, hex.EncodeToString(sum[:]))
	old := API
	defer func() { API = old }()
	API = good.URL + "/latest"
	in, err := Check(context.Background(), "1.0.0", "windows")
	if err != nil || !in.Newer || in.Latest != "1.2.0" || in.SHA256 == "" {
		t.Fatalf("%+v %v", in, err)
	}
	dir := t.TempDir()
	p, err := Download(context.Background(), in, dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != string(exe) {
		t.Fatal("wrong file")
	}
	if cur, _ := Check(context.Background(), "1.2.0", "windows"); cur.Newer {
		t.Fatal("the same version was offered")
	}
	// a download that does not match is refused and nothing is left behind
	bad := feed(t, []byte("tampered"), hex.EncodeToString(sum[:]))
	API = bad.URL + "/latest"
	in, _ = Check(context.Background(), "1.0.0", "windows")
	dir2 := t.TempDir()
	if _, err := Download(context.Background(), in, dir2); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("a tampered installer was accepted: %v", err)
	}
	if es, _ := os.ReadDir(dir2); len(es) != 0 {
		t.Fatal("a rejected download was kept")
	}
	// a release with no hash is not offered
	nohash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v1.3.0","assets":[{"name":"halyard-1.3.0-setup.exe","browser_download_url":"http://x/exe"}]}`)
	}))
	defer nohash.Close()
	API = nohash.URL
	if in, err := Check(context.Background(), "1.0.0", "windows"); err == nil || in.Newer {
		t.Fatalf("a release without a hash was offered: %+v %v", in, err)
	}
}

// Arch and EmberRTOS Desktop do not update themselves: they say the package manager does, and make no network call.
func TestUpdateOnPackageManagerBuilds(t *testing.T) {
	old := API
	defer func() { API = old }()
	API = "http://127.0.0.1:1/never"
	Marker = filepath.Join(t.TempDir(), "none") // no marker: a distro package
	for _, goos := range []string{"linux"} {
		in, err := Check(context.Background(), "1.0.0", goos)
		if err != nil || !in.Managed || in.Newer || !strings.Contains(in.Statement, "package manager") || !strings.Contains(in.Statement, "pacman") || !strings.Contains(in.Statement, "zypper") {
			t.Fatalf("%s: %+v %v", goos, in, err)
		}
	}
}

// A Linux box set up by Halyard's own installer updates itself: it finds the package for its family, takes the hash from SHA256SUMS, and installs
// only what matches.
func TestLinuxInstallerBoxUpdatesItself(t *testing.T) {
	pkg := []byte("pretend deb")
	sum := sha256.Sum256(pkg)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":"v1.2.0","assets":[{"name":"halyard_1.2.0_amd64.deb","browser_download_url":"%s/pkg"},{"name":"halyard-1.2.0-1-x86_64.pkg.tar.zst","browser_download_url":"%s/other"},{"name":"SHA256SUMS","browser_download_url":"%s/sums"}]}`, srv.URL, srv.URL, srv.URL)
		case "/pkg":
			w.Write(pkg)
		case "/sums":
			fmt.Fprintf(w, "%s  halyard-1.2.0-1-x86_64.pkg.tar.zst\n%s  halyard_1.2.0_amd64.deb\n", strings.Repeat("0", 64), hex.EncodeToString(sum[:]))
		}
	}))
	defer srv.Close()
	oldAPI, oldMarker := API, Marker
	defer func() { API, Marker = oldAPI, oldMarker }()
	API = srv.URL + "/latest"
	Marker = filepath.Join(t.TempDir(), "installer")
	os.WriteFile(Marker, []byte("deb\n"), 0o644)
	in, err := Check(context.Background(), "1.0.0", "linux")
	if err != nil || in.Managed || !in.Auto || !in.Newer || in.File != "halyard_1.2.0_amd64.deb" || in.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("%+v %v", in, err)
	}
	// the arch family picks its own package and hash
	os.WriteFile(Marker, []byte("arch\n"), 0o644)
	if in, _ := Check(context.Background(), "1.0.0", "linux"); in.File != "halyard-1.2.0-1-x86_64.pkg.tar.zst" || in.SHA256 != strings.Repeat("0", 64) {
		t.Fatalf("%+v", in)
	}
	os.WriteFile(Marker, []byte("deb\n"), 0o644)
}

// SelfUpdate on Windows installs only an installer that matches the hash and is signed by the pinned certificate.
func TestSelfUpdateWindowsChecksHashAndSigner(t *testing.T) {
	exe := []byte("MZ pretend installer")
	sum := sha256.Sum256(exe)
	good := feed(t, exe, hex.EncodeToString(sum[:]))
	oldAPI := API
	defer func() { API = oldAPI }()
	API = good.URL + "/latest"
	signer := "Valid " + Thumbprint
	var ran []string
	r := func(name string, args ...string) ([]byte, error) {
		if name == "powershell" {
			return []byte(signer + "\n"), nil
		}
		ran = append(ran, name+" "+strings.Join(args, " "))
		return nil, nil
	}
	var log strings.Builder
	v, err := SelfUpdate(context.Background(), "1.0.0", "windows", r, &log)
	if err != nil || v != "1.2.0" || len(ran) != 1 || !strings.HasSuffix(ran[0], " /S") {
		t.Fatalf("%q %v %v\n%s", v, err, ran, log.String())
	}
	for _, bad := range []string{"HashMismatch " + Thumbprint, "NotSigned none", "Valid 0000000000000000000000000000000000000000"} {
		signer, ran = bad, nil
		if v, err := SelfUpdate(context.Background(), "1.0.0", "windows", r, &log); err == nil || v != "" || len(ran) != 0 {
			t.Fatalf("%s was run: %q %v %v", bad, v, err, ran)
		}
	}
	// the same version does nothing
	signer, ran = "Valid "+Thumbprint, nil
	if v, err := SelfUpdate(context.Background(), "1.2.0", "windows", r, &log); err != nil || v != "" || len(ran) != 0 {
		t.Fatalf("%q %v %v", v, err, ran)
	}
}

// A Mac build has no installer that replaces itself yet: it says how to update and makes no network call.
func TestUpdateCheckOnAMacIsAStatement(t *testing.T) {
	old := API
	defer func() { API = old }()
	API = "http://127.0.0.1:1/never"
	in, err := Check(context.Background(), "1.0.0", "darwin")
	if err != nil || !in.Managed || in.Auto || in.Statement != MacStatement {
		t.Fatalf("%+v %v", in, err)
	}
}
