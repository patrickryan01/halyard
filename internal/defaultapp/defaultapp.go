// Package defaultapp makes Halyard the default app for the documents, spreadsheets, presentations and PDFs it opens, the way each
// operating system allows. Linux sets the person's own MIME defaults with xdg-mime (freedesktop.org xdg-mime "default" and
// "query default"). Windows 10 and 11 never let a program take a default on its own, so Windows opens Settings > Apps > Default apps
// on Halyard's page (ms-settings:defaultapps?registeredAppMachine=Halyard, Microsoft Learn "Launch Windows Settings"), where the
// person confirms each type. Nothing here changes a default without the person asking for it.
package defaultapp

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Type is one kind of file Halyard opens.
type Type struct {
	Ext   string `json:"ext"`
	Mime  string `json:"mime"`
	Group string `json:"group"` // documents, sheets, slides, pdf
	// Default is false for types Halyard opens but never claims as a default (they are offered under Open with only).
	Default bool `json:"default"`
}

// Types lists every file ending Halyard opens on the desktop that belongs to an office file. It follows internal/office (Readable,
// ReadableSheets, ReadableDecks) and the PDF viewer. Legacy .doc, .dotx and .ppt are not here because Halyard does not open them.
var Types = []Type{
	{"docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "documents", true},
	{"odt", "application/vnd.oasis.opendocument.text", "documents", true},
	{"rtf", "application/rtf", "documents", true},
	{"txt", "text/plain", "documents", true},
	{"md", "text/markdown", "documents", false},
	{"xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "sheets", true},
	{"xls", "application/vnd.ms-excel", "sheets", true},
	{"xlsm", "application/vnd.ms-excel.sheet.macroEnabled.12", "sheets", false},
	{"ods", "application/vnd.oasis.opendocument.spreadsheet", "sheets", true},
	{"csv", "text/csv", "sheets", true},
	{"tsv", "text/tab-separated-values", "sheets", false},
	{"pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation", "slides", true},
	{"odp", "application/vnd.oasis.opendocument.presentation", "slides", true},
	{"pdf", "application/pdf", "pdf", true},
}

// DesktopID is the Linux desktop file Halyard installs.
const DesktopID = "halyard.desktop"

// MailtoMime is the scheme handler Linux keeps for mailto links: xdg-mime treats it as a type, and a mail link opens the program it names.
const MailtoMime = "x-scheme-handler/mailto"

// WindowsApp is the name Halyard is registered under in RegisteredApplications.
const WindowsApp = "Halyard"

// Claimed returns the types Halyard asks to be the default for.
func Claimed() []Type {
	var out []Type
	for _, t := range Types {
		if t.Default {
			out = append(out, t)
		}
	}
	return out
}

// State is what the window shows.
type State struct {
	OS        string `json:"os"`
	Supported bool   `json:"supported"`
	// Mode is "set" when Halyard can set the defaults itself and "settings" when the operating system asks the person to choose.
	Mode    string   `json:"mode"`
	Total   int      `json:"total"`
	Default int      `json:"default"`
	Missing []string `json:"missing"`
	// Types is each claimed ending and whether Halyard opens it now, for the checklist the window shows while the person confirms them.
	Types []TypeState `json:"types"`
}

// TypeState is one file ending and whether Halyard is its default.
type TypeState struct {
	Ext     string `json:"ext"`
	Default bool   `json:"default"`
}

// Runner runs a command and returns its output. Tests replace it.
type Runner func(name string, args ...string) (string, error)

func run(name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	hide(c)
	b, err := c.Output()
	return string(b), err
}

// windowsDefaults is replaced by tests.
var windowsDefaults = effectiveDefaults

// Status says how many of the claimed types open in Halyard by default.
func Status() State { return statusFor(runtime.GOOS, run) }

// Apply makes Halyard the default where the system lets it set one, or opens the system's own page where the person must choose.
func Apply() (State, error) { return applyFor(runtime.GOOS, run) }

func statusFor(goos string, r Runner) State {
	st := State{OS: goos, Total: len(Claimed())}
	switch goos {
	case "linux":
		st.Supported, st.Mode = true, "set"
		for _, t := range Claimed() {
			out, err := r("xdg-mime", "query", "default", t.Mime)
			if err == nil && strings.TrimSpace(out) == DesktopID {
				st.Default++
			} else {
				st.Missing = append(st.Missing, t.Ext)
			}
		}
		// mail links count with the files: Halyard is a mail client, so a mailto link in a browser opens a new message here
		st.Total++
		if out, err := r("xdg-mime", "query", "default", MailtoMime); err == nil && strings.TrimSpace(out) == DesktopID {
			st.Default++
		} else {
			st.Missing = append(st.Missing, "mailto")
		}
	case "windows":
		st.Supported, st.Mode = true, "settings"
		claimed := Claimed()
		exts := make([]string, len(claimed))
		for i, t := range claimed {
			exts[i] = t.Ext
		}
		// the program Windows really uses for each ending, not a registry guess: a default Windows keeps in its own protected store
		// (or sets by policy) counts the same as one the person just chose
		progs := windowsDefaults(exts)
		for i, t := range claimed {
			if strings.HasPrefix(progs[i], "Halyard.") {
				st.Default++
			} else {
				st.Missing = append(st.Missing, t.Ext)
			}
		}
	}
	if st.Types == nil && st.Total > 0 {
		miss := map[string]bool{}
		for _, m := range st.Missing {
			miss[m] = true
		}
		for _, t := range Claimed() {
			st.Types = append(st.Types, TypeState{Ext: t.Ext, Default: !miss[t.Ext]})
		}
	}
	return st
}

func applyFor(goos string, r Runner) (State, error) {
	switch goos {
	case "linux":
		// xdg-mime writes ~/.config/mimeapps.list and fails when the folder is not there yet (a new account that never ran a desktop app)
		if d, err := os.UserConfigDir(); err == nil {
			_ = os.MkdirAll(d, 0o700)
		}
		args := []string{"default", DesktopID}
		for _, t := range Claimed() {
			args = append(args, t.Mime)
		}
		if _, err := r("xdg-mime", args...); err != nil {
			return statusFor(goos, r), err
		}
		if _, err := r("xdg-mime", "default", DesktopID, MailtoMime); err != nil {
			return statusFor(goos, r), err
		}
	case "windows":
		// the documented page for one app: the person confirms each type there
		if _, err := r("rundll32", "url.dll,FileProtocolHandler", "ms-settings:defaultapps?registeredAppMachine="+WindowsApp); err != nil {
			return statusFor(goos, r), err
		}
	}
	return statusFor(goos, r), nil
}
