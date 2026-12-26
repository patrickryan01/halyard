//go:build !windows

package main

// webviewDir is empty off Windows: only WebView2 takes a profile folder from the program.
func webviewDir() (string, error) { return "", nil }
