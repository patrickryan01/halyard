//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// webviewDir is the folder WebView2 keeps its profile in, chosen here instead of left to the default.
//
// The default is %APPDATA%\<exe name>\EBWebView (Roaming, named after halyard.exe). A copy of the program started from an elevated
// installer's finish page created that folder with an administrator's token, and every later normal start was refused with "We
// couldn't create the data directory". So the profile is now per user under %LOCALAPPDATA%\Halyard (a browser profile is a cache
// and must not roam), a program that does run elevated gets a folder of its own so the two never meet, and nothing running as the
// SYSTEM update task ever creates one: halyardctl never opens a window.
func webviewDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		d, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		base = d
	}
	name := "WebView2"
	if windows.GetCurrentProcessToken().IsElevated() {
		name = "WebView2-admin"
	}
	dir := filepath.Join(base, "Halyard", name)
	for try := 0; try < 4; try++ {
		d := dir
		if try > 0 {
			d = fmt.Sprintf("%s-%d", dir, try)
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			log.Printf("webview folder %s: %v", d, err)
			continue
		}
		probe := filepath.Join(d, ".halyard-write-test")
		if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
			log.Printf("webview folder %s is not writable: %v", d, err)
			continue
		}
		_ = os.Remove(probe)
		if try == 0 && name == "WebView2" {
			migrateLegacyWebview(d)
		}
		return d, nil
	}
	return "", fmt.Errorf("no writable folder for the window under %s", base)
}

// legacyKeep is what a person built up in the old profile and would miss: the window's own settings (Local Storage), the offline editing
// store (IndexedDB) and cookies. Sign-ins are not in it: mail tokens, passwords and the Hearth token live in the Windows Credential
// Manager through the core, never in the window's profile.
var legacyKeep = []string{`Default\Local Storage`, `Default\IndexedDB`, `Default\Network\Cookies`, `Default\Network\Cookies-journal`}

// migrateLegacyWebview carries legacyKeep from %APPDATA%\halyard.exe\EBWebView (where versions before 1.0.15 let WebView2 keep its
// profile) into the new profile folder, once, before the window opens, then removes the old folder. Whatever cannot be copied is
// skipped and logged; the old folder is removed only when everything that exists was copied.
func migrateLegacyWebview(dir string) {
	app := os.Getenv("APPDATA")
	if app == "" {
		return
	}
	old := filepath.Join(app, "halyard.exe")
	src := filepath.Join(old, "EBWebView")
	if _, err := os.Stat(old); err != nil {
		return
	}
	copied, failed := 0, 0
	if _, err := os.Stat(filepath.Join(dir, "Default")); err != nil { // a profile that already exists keeps what it has
		for _, rel := range legacyKeep {
			from, to := filepath.Join(src, rel), filepath.Join(dir, rel)
			if _, err := os.Stat(from); err != nil {
				continue
			}
			if err := copyTree(from, to); err != nil {
				log.Printf("could not carry %s over from the old window profile: %v", rel, err)
				failed++
				continue
			}
			copied++
		}
	}
	if failed > 0 {
		return // keep the old folder: something was not carried over
	}
	if err := os.RemoveAll(old); err != nil {
		log.Printf("could not remove the old window profile %s: %v", old, err)
	} else {
		log.Printf("moved the old window profile %s into %s (%d parts carried over)", old, dir, copied)
	}
}

func copyTree(from, to string) error {
	st, err := os.Stat(from)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		b, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		return os.WriteFile(to, b, 0o600)
	}
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o700)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o600)
	})
}
