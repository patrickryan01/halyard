//go:build !windows && !darwin

package api

// platformLocale: on Linux and the rest the environment (LC_ALL, LC_MESSAGES, LANG) is the locale.
func platformLocale() string { return "" }
