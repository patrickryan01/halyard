//go:build !windows

package defaultapp

// effectiveDefaults is Windows only: Linux asks xdg-mime and Android asks the system's own dialog.
func effectiveDefaults(exts []string) []string { return make([]string, len(exts)) }
