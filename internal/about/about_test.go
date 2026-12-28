package about

import (
	"os"
	"regexp"
	"strings"
	"testing"

	sourcefiles "github.com/patrickryan01/halyard"
)

func TestDesktopNoticesCoverTheBundles(t *testing.T) {
	in, err := Get(Desktop)
	if err != nil {
		t.Fatal(err)
	}
	groups := map[string]int{}
	for _, c := range in.Notices {
		groups[c.Group]++
		if c.Name == "" || c.License == "" || c.ID == "" {
			t.Errorf("incomplete component %+v", c)
		}
		_, text, err := Notice(Desktop, c.ID)
		if err != nil || len(strings.TrimSpace(text)) < 20 {
			t.Errorf("%s has no license text (%v)", c.Name, err)
		}
	}
	for _, g := range []string{"Go libraries", "Document editors", "Spell checker", "Emoji", "Fonts", "PDF viewer"} {
		if groups[g] == 0 {
			t.Errorf("no components in %q", g)
		}
	}
	// every package named in the editor notice files is in the list
	for _, f := range []string{"editor", "richdoc", "math", "spell"} {
		raw, _ := sourcefiles.FS.ReadFile("internal/office/static/" + f + "-licenses.txt")
		n := len(regexp.MustCompile(`(?m)^\S.*@\S+ \([^)]+\)\n-{20,}$`).FindAll(raw, -1))
		got := 0
		for _, c := range in.Notices {
			if strings.HasPrefix(c.ID, f+":") {
				got++
			}
		}
		if n == 0 || got != n {
			t.Errorf("%s: file names %d packages, list has %d", f, n, got)
		}
	}
}

func TestLicenseNamesHalyard(t *testing.T) {
	l, err := License()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l, "Halyard") || !strings.Contains(l, "EmberNet Source License Agreement 1.0") {
		t.Fatal("the license does not name Halyard")
	}
	if LicenseLine != "Halyard is source available under the EmberNet Source License Agreement 1.0" {
		t.Fatal(LicenseLine)
	}
}

// Every Go module that a shipped binary compiles is in NOTICES/go-modules.txt, and every module in go.mod is either there or named as not shipped.
func TestGoModulesAreAllNoticed(t *testing.T) {
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Skip("no checkout")
	}
	raw, _ := sourcefiles.FS.ReadFile("NOTICES/go-modules.txt")
	text := string(raw)
	skipped := ""
	if i := strings.Index(text, "# not-shipped:"); i >= 0 {
		skipped = text[i:]
	}
	re := regexp.MustCompile(`(?m)^\s*(\S+) (v\S+)`)
	for _, m := range re.FindAllStringSubmatch(strings.SplitN(string(mod), "replace", 2)[0], -1) {
		if m[1] == "module" || m[1] == "go" || m[1] == "require" {
			continue
		}
		if !strings.Contains(text, "\n"+m[1]+"@") && !strings.Contains(skipped, m[1]+"@") {
			t.Errorf("%s is in go.mod but neither noticed nor named as not shipped: run go run ./tools/gennotices > NOTICES/go-modules.txt", m[1])
		}
	}
}

func TestAndroidNoticesFromTheirFile(t *testing.T) {
	in, err := Get(Android)
	if err != nil {
		t.Fatal(err)
	}
	var libs int
	for _, c := range in.Notices {
		if c.Group == "Android libraries" {
			libs++
		}
	}
	if libs < 10 {
		t.Fatalf("only %d Android libraries", libs)
	}
}
