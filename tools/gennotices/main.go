// Command gennotices writes NOTICES/go-modules.txt: the license text of every Go module that is compiled into a shipped
// Halyard binary (the desktop app, the background service, the command line tool and the phone core, on Linux, Windows and
// Android), plus the Go standard library. It reads the module graph with `go list -deps`, so a module that is in go.mod but
// reaches no binary is named at the end of the file instead.
//
//	go run ./tools/gennotices > NOTICES/go-modules.txt
//
// With -android it reads the output of `gradle :app:dependencies --configuration releaseRuntimeClasspath` (and the same for :pdftools) on
// standard input and writes NOTICES/android-libraries.txt, the libraries the phone app is built with:
//
//	gradle -q :app:dependencies --configuration releaseRuntimeClasspath :pdftools:dependencies --configuration releaseRuntimeClasspath | go run ./tools/gennotices -android > NOTICES/android-libraries.txt
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type target struct{ goos, goarch, pkg, tags string }

var targets = []target{
	{"linux", "amd64", "./cmd/halyard", "desktop,production,webkit2_41"},
	{"linux", "amd64", "./cmd/halyardd", ""},
	{"linux", "amd64", "./cmd/halyardctl", ""},
	{"windows", "amd64", "./cmd/halyard", "desktop,production"},
	{"windows", "amd64", "./cmd/halyardd", ""},
	{"windows", "amd64", "./cmd/halyardctl", ""},
	{"android", "arm64", "./mobile", ""},
	{"js", "wasm", "./cmd/sheetswasm", ""},
}

type pkg struct {
	Standard bool
	Module   *struct {
		Path, Version, Dir string
		Main               bool
		Replace            *struct{ Path, Version, Dir string }
	}
}

func die(err error) { fmt.Fprintln(os.Stderr, "gennotices:", err); os.Exit(1) }

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-android" {
		android()
		return
	}
	mods := map[string]string{} // "path@version" -> dir
	for _, t := range targets {
		args := []string{"list", "-deps", "-json=Standard,Module"}
		if t.tags != "" {
			args = append(args, "-tags", t.tags)
		}
		args = append(args, t.pkg)
		c := exec.Command("go", args...)
		c.Env = append(os.Environ(), "GOOS="+t.goos, "GOARCH="+t.goarch, "CGO_ENABLED=1")
		out, err := c.Output()
		if err != nil {
			die(fmt.Errorf("%s %s: %w", t.goos, t.pkg, err))
		}
		dec := json.NewDecoder(bytes.NewReader(out))
		for dec.More() {
			var p pkg
			if err := dec.Decode(&p); err != nil {
				die(err)
			}
			if p.Standard || p.Module == nil || p.Module.Main {
				continue
			}
			dir, ver := p.Module.Dir, p.Module.Version
			if r := p.Module.Replace; r != nil {
				if r.Dir != "" {
					dir = r.Dir
				}
				if r.Version != "" {
					ver = r.Version
				}
			}
			if ver == "" {
				ver = "local"
			}
			mods[p.Module.Path+"@"+ver] = dir
		}
	}
	keys := make([]string, 0, len(mods))
	for k := range mods {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	fmt.Fprintf(w, "Third-party Go software inside the Halyard apps (%d modules and the Go standard library).\nWritten by tools/gennotices; do not edit by hand.\n\n", len(keys))
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		die(err)
	}
	section(w, "Go standard library@"+strings.TrimPrefix(runtimeVersion(), "go"), filepath.Join(strings.TrimSpace(string(goroot))), "BSD-3-Clause")
	for _, k := range keys {
		section(w, k, mods[k], "")
	}
	// modules in go.mod that no shipped binary compiles
	gm, err := exec.Command("go", "list", "-m", "-f", "{{.Path}}@{{.Version}}", "all").Output()
	if err != nil {
		die(err)
	}
	used := map[string]bool{}
	for k := range mods {
		used[k] = true
	}
	var skipped []string
	for _, l := range strings.Fields(string(gm)) {
		if strings.HasSuffix(l, "@") || !strings.Contains(l, "@") {
			continue // the main module
		}
		if !used[l] && !strings.Contains(l, "go-webview2") {
			skipped = append(skipped, l)
		}
	}
	sort.Strings(skipped)
	fmt.Fprintf(w, "# not-shipped: %s\n", strings.Join(skipped, " "))
}

func runtimeVersion() string {
	o, err := exec.Command("go", "env", "GOVERSION").Output()
	if err != nil {
		die(err)
	}
	return strings.TrimSpace(string(o))
}

func section(w *bufio.Writer, name, dir, spdx string) {
	text := ""
	for _, n := range []string{"LICENSE", "LICENSE.md", "LICENSE.txt", "LICENCE", "COPYING", "COPYING.md", "License", "license"} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil {
			text = string(b)
			break
		}
	}
	if text == "" {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			u := strings.ToUpper(e.Name())
			if strings.HasPrefix(u, "LICENSE") || strings.HasPrefix(u, "COPYING") || strings.HasPrefix(u, "UNLICENSE") {
				if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
					text += string(b) + "\n"
				}
			}
		}
	}
	// a module Halyard carries with a change of its own says so beside the license
	if b, err := os.ReadFile(filepath.Join(dir, "HALYARD-NOTICE.txt")); err == nil {
		text = strings.TrimSpace(text) + "\n\n" + strings.TrimSpace(string(b))
	}
	if strings.TrimSpace(text) == "" {
		die(fmt.Errorf("no license file in %s (%s)", dir, name))
	}
	if spdx == "" {
		spdx = detect(text)
	}
	fmt.Fprintf(w, "%s (%s)\n%s\n%s\n\n", name, spdx, strings.Repeat("-", 60), strings.TrimSpace(text))
}

func detect(t string) string {
	l := strings.ToLower(t)
	switch {
	case strings.Contains(l, "apache license") && strings.Contains(l, "version 2.0"):
		return "Apache-2.0"
	case strings.Contains(l, "mozilla public license") && strings.Contains(l, "2.0"):
		return "MPL-2.0"
	case strings.Contains(l, "permission to use, copy, modify, and/or distribute") || strings.Contains(l, "permission to use, copy, modify, and distribute this software for any purpose"):
		return "ISC"
	case strings.Contains(l, "permission is hereby granted, free of charge"):
		return "MIT"
	case strings.Contains(l, "redistribution and use in source and binary forms") && strings.Contains(l, "neither the name"):
		return "BSD-3-Clause"
	case strings.Contains(l, "redistribution and use in source and binary forms"):
		return "BSD-2-Clause"
	case strings.Contains(l, "this is free and unencumbered software"):
		return "Unlicense"
	}
	return "see text"
}

var nextHeader = regexp.MustCompile(`\n\n\S[^\n]*@\S+ \([^)]+\)\n-{20,}\n`)

var gradleLine = regexp.MustCompile(`[+\\]--- ([\w.\-]+):([\w.\-]+):([\w.\-]+)(?: -> ([\w.\-]+))?`)

// android writes the libraries of the phone app. Every one of them is Apache-2.0 (the AndroidX libraries, Kotlin, kotlinx, OpenCV, Guava's
// listenablefuture and AutoValue's annotations); the license text is the one in NOTICES/go-modules.txt, written once and named by each entry.
func android() {
	in, err := os.ReadFile("NOTICES/go-modules.txt")
	if err != nil {
		die(err)
	}
	i := strings.Index(string(in), "github.com/pdfcpu/pdfcpu@")
	if i < 0 {
		die(fmt.Errorf("no Apache-2.0 text in NOTICES/go-modules.txt"))
	}
	blk := string(in)[i:]
	blk = blk[strings.Index(blk, "------\n")+len("------\n"):]
	if n := nextHeader.FindStringIndex(blk); n != nil {
		blk = blk[:n[0]]
	}
	blk = strings.TrimSpace(blk)
	libs := map[string]string{}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if strings.Contains(l, "(c)") || strings.Contains(l, "project :") {
			continue
		}
		if m := gradleLine.FindStringSubmatch(l); m != nil {
			v := m[3]
			if m[4] != "" {
				v = m[4]
			}
			libs[m[1]+":"+m[2]] = v
		}
	}
	keys := make([]string, 0, len(libs))
	for k := range libs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	fmt.Fprintf(w, "Third-party libraries inside the Halyard phone app (%d libraries, all Apache-2.0).\nWritten by tools/gennotices -android; do not edit by hand.\n\n", len(keys))
	fmt.Fprintf(w, "license:Apache-2.0@2.0 (Apache-2.0)\n%s\n%s\n\n", strings.Repeat("-", 60), blk)
	for _, k := range keys {
		owner := "The Android Open Source Project"
		switch {
		case strings.HasPrefix(k, "org.jetbrains"):
			owner = "JetBrains s.r.o. and Kotlin Programming Language contributors"
		case strings.HasPrefix(k, "org.opencv"):
			owner = "OpenCV team"
		case strings.HasPrefix(k, "com.google"):
			owner = "Google LLC"
		}
		fmt.Fprintf(w, "%s@%s (Apache-2.0)\n%s\n@license:Apache-2.0\nCopyright %s\n\n", k, libs[k], strings.Repeat("-", 60), owner)
	}
}
