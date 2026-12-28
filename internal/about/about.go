// Package about is what the About screen shows: the version and build, the license and every third party notice that ships with the
// app, all read from the files the build carries (the repository's LICENSE and NOTICES, and the notices beside the vendored bundles).
package about

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"

	sourcefiles "github.com/patrickryan01/halyard"
	"github.com/patrickryan01/halyard/internal/brand"
)

// LicenseName is the license Halyard is under.
const LicenseName = "EmberNet Source License Agreement 1.0"

// LicenseLine is the sentence the About screen shows under the version.
const LicenseLine = "Halyard is source available under the " + LicenseName

// Info is the top of the About screen.
type Info struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Build       string `json:"build"`
	LicenseName string `json:"licenseName"`
	LicenseLine string `json:"licenseLine"`
	Copyright   string `json:"copyright"`
	Website     string `json:"website"`
	Platform    string `json:"platform"`
	// Notices is every bundled third party component, in the order the list shows them.
	Notices []Component `json:"notices"`
}

// Component is one bundled third party component and the license it comes under.
type Component struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	License string `json:"license"`
	Group   string `json:"group"`
}

// Platforms: the phone app carries the Go core and the Android libraries; the computer app carries the Go core and the web bundles.
const (
	Desktop = "desktop"
	Android = "android"
)

type source struct {
	key, group, file string
	platforms        []string
	whole            string // when set, the file is one component with this name and license
	license          string
}

var (
	both    = []string{Desktop, Android}
	desktop = []string{Desktop}
	phone   = []string{Android}
)

// The notice files, in the order the list shows them. A file with many components lists each one under a header line and a rule;
// a file marked whole is one component.
var sources = []source{
	{key: "go", group: "Go libraries", file: "NOTICES/go-modules.txt", platforms: both},
	{key: "android", group: "Android libraries", file: "NOTICES/android-libraries.txt", platforms: phone},
	{key: "hearth", group: "Document editors", file: "internal/office/NOTICE.md", platforms: desktop, whole: "Hearth editors and converters (Fireball Industries LLC)", license: "EmberNet Source License Agreement 1.0"},
	{key: "editor", group: "Document editors", file: "internal/office/static/editor-licenses.txt", platforms: desktop},
	{key: "richdoc", group: "Document editors", file: "internal/office/static/richdoc-licenses.txt", platforms: desktop},
	{key: "math", group: "Document editors", file: "internal/office/static/math-licenses.txt", platforms: desktop},
	{key: "spell", group: "Spell checker", file: "internal/office/static/spell-licenses.txt", platforms: desktop},
	{key: "emoji", group: "Emoji", file: "internal/office/static/emoji-licenses.txt", platforms: desktop},
	{key: "dict", group: "Spell checker", file: "internal/office/static/spell/LICENSE.txt", platforms: desktop, whole: "en_US Hunspell dictionary", license: "see text"},
	{key: "fonts", group: "Fonts", file: "internal/office/static/fonts/LICENSES.txt", platforms: desktop, whole: "Editor fonts: Inter, Lato, Merriweather, Open Sans, Roboto and Roboto Slab", license: "SIL-OFL-1.1 and Apache-2.0"},
	{key: "embedpdf", group: "PDF viewer", file: "ui/web/vendor/embedpdf/LICENSE", platforms: desktop, whole: "EmbedPDF", license: "MIT"},
	{key: "pdfium", group: "PDF viewer", file: "ui/web/vendor/embedpdf/PDFIUM-LICENSE", platforms: desktop, whole: "PDFium", license: "BSD-3-Clause"},
}

var head = regexp.MustCompile(`^(\S.*?)@(\S+)(?: \(([^)]+)\))?$`)

type parsed struct {
	Component
	text string
}

func readText(file string) (string, error) {
	b, err := sourcefiles.FS.ReadFile(file)
	return string(b), err
}

// parse splits a notice file into its components. A component starts at a header line, name@version with the license in brackets,
// that is followed by a line of dashes.
func parse(s source) ([]parsed, error) {
	raw, err := readText(s.file)
	if err != nil {
		return nil, err
	}
	if s.whole != "" {
		text := strings.TrimSpace(raw)
		return []parsed{{Component{ID: s.key, Name: s.whole, License: s.license, Group: s.group}, text}}, nil
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	rule := func(l string) bool { return len(l) >= 20 && strings.Trim(l, "-") == "" }
	var out []parsed
	var cur *parsed
	var buf []string
	flush := func() {
		if cur != nil {
			cur.text = strings.TrimSpace(strings.Join(buf, "\n"))
			out = append(out, *cur)
		}
		cur, buf = nil, nil
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if i+1 < len(lines) && rule(lines[i+1]) && !rule(l) && !strings.HasPrefix(l, "#") {
			if m := head.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
				flush()
				lic := m[3]
				cur = &parsed{Component: Component{Name: m[1], Version: m[2], License: lic, Group: s.group}}
				i++ // the rule
				continue
			}
		}
		if cur != nil {
			if strings.HasPrefix(l, "# not-shipped:") {
				continue
			}
			buf = append(buf, l)
		}
	}
	flush()
	// a component that points at a license written once in the same file
	shared := map[string]string{}
	for _, p := range out {
		if strings.HasPrefix(p.Name, "license:") {
			shared[strings.TrimPrefix(p.Name, "license:")] = p.text
		}
	}
	var res []parsed
	n := 0
	for _, p := range out {
		if strings.HasPrefix(p.Name, "license:") {
			continue
		}
		if t, ok := strings.CutPrefix(p.text, "@license:"); ok {
			key, rest, _ := strings.Cut(t, "\n")
			if body, ok := shared[strings.TrimSpace(key)]; ok {
				p.text = strings.TrimSpace(rest) + "\n\n" + body
			}
		}
		if p.License == "" {
			p.License = guess(p.text)
		}
		p.ID = s.key + ":" + itoa(n)
		n++
		res = append(res, p)
	}
	return res, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

func guess(t string) string {
	l := strings.ToLower(t)
	switch {
	case strings.Contains(l, "permission is hereby granted, free of charge"):
		return "MIT"
	case strings.Contains(l, "apache license"):
		return "Apache-2.0"
	case strings.Contains(l, "redistribution and use in source and binary forms"):
		return "BSD"
	}
	return "see text"
}

func has(list []string, p string) bool {
	for _, x := range list {
		if x == p {
			return true
		}
	}
	return false
}

func load(platform string) ([]parsed, error) {
	var all []parsed
	for _, s := range sources {
		if !has(s.platforms, platform) {
			continue
		}
		p, err := parse(s)
		if err != nil {
			if s.key == "android" {
				// the Android notices are written with the phone app; a checkout without them still opens
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
			}
			return nil, err
		}
		all = append(all, p...)
	}
	return all, nil
}

// Get is the About screen for one platform ("desktop" or "android").
func Get(platform string) (Info, error) {
	if platform != Android {
		platform = Desktop
	}
	ps, err := load(platform)
	if err != nil {
		return Info{}, err
	}
	comps := make([]Component, 0, len(ps))
	for _, p := range ps {
		comps = append(comps, p.Component)
	}
	return Info{
		Name: brand.Name, Version: brand.Version, Build: brand.Build(), LicenseName: LicenseName, LicenseLine: LicenseLine,
		Copyright: "© 2026 " + brand.Owner, Website: brand.Website, Platform: platform, Notices: comps,
	}, nil
}

// License is the full text of Halyard's own license.
func License() (string, error) { return readText("LICENSE") }

// Notice is the license text of one component, by the id the list carries.
func Notice(platform, id string) (Component, string, error) {
	ps, err := load(platform)
	if err != nil {
		return Component{}, "", err
	}
	for _, p := range ps {
		if p.ID == id {
			return p.Component, p.text, nil
		}
	}
	return Component{}, "", errors.New("no such notice")
}
