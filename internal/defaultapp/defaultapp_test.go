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
			if args[2] != MailtoMime {
				got = args
			}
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
	if s := statusFor("linux", r); s.Default != 0 || s.Total != len(Claimed())+1 {
		t.Fatalf("%+v", s)
	}
	s, err := applyFor("linux", r)
	if err != nil || s.Default != s.Total || len(got) != 2+len(Claimed()) || got[1] != DesktopID {
		t.Fatalf("%+v %v %v", s, err, got)
	}
	if !set[MailtoMime] {
		t.Fatal("mailto was not set")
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

func TestWindowsStatusReadsWhatWindowsReallyUses(t *testing.T) {
	old := windowsDefaults
	defer func() { windowsDefaults = old }()
	windowsDefaults = func(exts []string) []string {
		out := make([]string, len(exts))
		for i, e := range exts {
			switch e {
			case "docx":
				out[i] = "Word.Document.12" // the person's own choice stays
			case "pdf":
				out[i] = "Halyard.PDF"
			case "csv":
				out[i] = "Halyard.Spreadsheet"
			}
		}
		return out
	}
	s := statusFor("windows", nil)
	if s.Default != 2 || s.Total != len(Claimed()) || len(s.Types) != s.Total {
		t.Fatalf("%+v", s)
	}
	for _, ty := range s.Types {
		if want := ty.Ext == "pdf" || ty.Ext == "csv"; ty.Default != want {
			t.Fatalf("%s: %v", ty.Ext, ty.Default)
		}
	}
}
