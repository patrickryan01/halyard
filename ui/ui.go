// Package ui embeds the web front end.
package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed web
var assets embed.FS

// Handler serves the front end.
func Handler() http.Handler {
	sub, _ := fs.Sub(assets, "web")
	return http.FileServer(http.FS(sub))
}

// Has reports whether the front end has a file at this path.
func Has(p string) bool {
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return true
	}
	f, err := assets.Open("web/" + p)
	if err != nil {
		return false
	}
	f.Close()
	return true
}
