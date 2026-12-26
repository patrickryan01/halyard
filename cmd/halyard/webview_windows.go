//go:build windows

package main

import (
	"fmt"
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
	// the legacy folder is only a cache: take it out of the way so a bad one left by an older version cannot be picked up again
	removeLegacyWebview()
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
		return d, nil
	}
	return "", fmt.Errorf("no writable folder for the window under %s", base)
}

// removeLegacyWebview deletes %APPDATA%\halyard.exe, where versions before 1.0.15 let WebView2 keep its profile.
func removeLegacyWebview() {
	app := os.Getenv("APPDATA")
	if app == "" {
		return
	}
	old := filepath.Join(app, "halyard.exe")
	if _, err := os.Stat(old); err != nil {
		return
	}
	if err := os.RemoveAll(old); err != nil {
		log.Printf("could not remove the old window profile %s: %v", old, err)
	} else {
		log.Printf("removed the old window profile %s", old)
	}
}
