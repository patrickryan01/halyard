//go:build darwin

package main

import "github.com/wailsapp/wails/v2/pkg/options/mac"

// macOptions is what a Mac needs that the other systems do not: Finder hands over the files a person double-clicks and the mailto links
// they click as events, not as arguments, so the window gets two callbacks. The About box is the menu's own.
func macOptions(name, about string, file func(string), url func(string)) *mac.Options {
	return &mac.Options{
		About:      &mac.AboutInfo{Title: name, Message: about},
		OnFileOpen: file,
		OnUrlOpen:  url,
	}
}
