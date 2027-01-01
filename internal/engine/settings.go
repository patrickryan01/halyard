package engine

import "sort"

// SettingDefaults are the settings a person reads and changes, each with what it is until set. The window, the command line and the MCP
// server all take their list from here, so a setting added once shows up everywhere and none is left out of `halyard settings`.
var SettingDefaults = map[string]string{
	"theme":               "auto",
	"density":             "comfortable",
	"loadImages":          "false",
	"notifications":       "true",
	"undoSeconds":         "10",
	"language":            "auto",
	"shortcuts":           "{}",
	"receipts":            "ask",
	"tray":                "true",
	"startMinimized":      "false",
	"conversations":       "true",
	"defaultProtect":      "pgp",
	"signAll":             "false",
	"encryptWhenPossible": "false",
	"spellcheck":          "true",
	"notifySound":         "true", // a notification plays a sound, as they always did; off makes them silent
	"composeFormat":       "html", // plain: new messages are written and sent as plain text
	"archiveAfterReply":   "false",
	"sideOpen":            "",
	"chatHidden":          "false",
	// on by default: the window offers to make Halyard the default app for office files and PDFs, and the person confirms
	"defaultApp":      "true",
	"defaultAppAsked": "false",
}

// SettingKeys lists the setting names in order.
func SettingKeys() []string {
	keys := make([]string, 0, len(SettingDefaults))
	for k := range SettingDefaults {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Settings reads every setting, giving each its default when nothing was set.
func (e *Engine) Settings() map[string]string {
	out := make(map[string]string, len(SettingDefaults))
	for k, d := range SettingDefaults {
		out[k] = e.St.Setting(k, d)
	}
	return out
}
