package defaultapp

import (
	"strings"
	"testing"
)

func TestLinuxApplySetsEveryClaimedType(t *testing.T) {
	var got []string
	set := map[string]bool{}
	r := func(name string, args ...string) (string, error) {
		if name == "xdg-mime" && args[0] == "default" {
			got = args
			for _, m := range args[2:] {
				set[m] = true
			}
			return "", nil
		}
		if name == "xdg-mime" && args[0] == "query" {
			if set[args[2]] {
				return DesktopID + "\n", nil
			}
			return "other.desktop\n", nil
		}
		return "", nil
	}
	if s := statusFor("linux", r); s.Default != 0 || s.Total != len(Claimed()) {
		t.Fatalf("%+v", s)
	}
	s, err := applyFor("linux", r)
	if err != nil || s.Default != s.Total || len(got) != 2+len(Claimed()) || got[1] != DesktopID {
		t.Fatalf("%+v %v %v", s, err, got)
	}
	// html never becomes Halyard's by default
	for _, m := range got {
		if strings.Contains(m, "html") {
			t.Fatal(m)
		}
	}
}

func TestWindowsOpensSettingsPage(t *testing.T) {
	var cmd []string
	r := func(name string, args ...string) (string, error) {
		if name == "rundll32" {
			cmd = append([]string{name}, args...)
		}
		return "", nil
	}
	applyFor("windows", r)
	if len(cmd) < 3 || cmd[2] != "ms-settings:defaultapps?registeredAppMachine=Halyard" {
		t.Fatal(cmd)
	}
}
