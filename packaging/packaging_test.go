package packaging

import (
	"github.com/patrickryan01/halyard/internal/defaultapp"
	"os"
	"strings"
	"testing"
)

func read(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The program is offered as the handler for mailto: links on every system it is packaged for.
func TestPackagesRegisterTheMailtoHandler(t *testing.T) {
	if d := read(t, "common/halyard.desktop"); !strings.Contains(d, "x-scheme-handler/mailto") || !strings.Contains(d, "Exec=halyard %U") {
		t.Fatal("the Linux desktop entry does not handle mailto links")
	}
	n := read(t, "windows/halyard.nsi")
	for _, want := range []string{`URLAssociations" "mailto"`, `Halyard.Url.mailto\shell\open\command`} {
		if !strings.Contains(n, want) {
			t.Fatalf("the Windows installer does not register %q", want)
		}
	}
}

// The command line tool is in every package.
func TestPackagesShipTheCommandLine(t *testing.T) {
	for _, p := range []string{"arch/PKGBUILD", "rpm/halyard.spec", "windows/halyard.nsi", "build.sh"} {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if !strings.Contains(read(t, p), "halyardctl") {
			t.Errorf("%s does not ship halyardctl", p)
		}
	}
}

// Halyard is offered for the document, spreadsheet and presentation files it opens, on Linux and on Windows.
func TestPackagesOfferTheFilesItOpens(t *testing.T) {
	d := read(t, "common/halyard.desktop")
	for _, want := range []string{"wordprocessingml.document", "spreadsheetml.sheet", "presentationml.presentation", "opendocument.text", "opendocument.spreadsheet", "opendocument.presentation", "text/csv"} {
		if !strings.Contains(d, want) {
			t.Errorf("the desktop entry does not offer %s", want)
		}
	}
	n := read(t, "windows/halyard.nsi")
	for _, want := range []string{`AssocFile "docx"`, `AssocFile "xlsx"`, `AssocFile "pptx"`, `ProgID "Halyard.PDF"`, `AssocFile "pdf" "Halyard.PDF"`, `Halyard.Document`, `UnassocFile "xlsx" "Halyard.Spreadsheet"`, `DeleteRegKey HKLM "Software\Classes\Halyard.Spreadsheet"`} {
		if !strings.Contains(n, want) {
			t.Errorf("the Windows installer does not register %q", want)
		}
	}
}

// Every file ending Halyard opens is offered by both installers, and each one Halyard claims as a default is a MIME type on the Linux entry.
func TestEveryOpenedTypeIsRegistered(t *testing.T) {
	d := read(t, "common/halyard.desktop")
	n := read(t, "windows/halyard.nsi")
	for _, ty := range defaultapp.Types {
		if !strings.Contains(d, ty.Mime+";") {
			t.Errorf("the desktop entry does not offer %s (%s)", ty.Ext, ty.Mime)
		}
		if !strings.Contains(n, `AssocFile "`+ty.Ext+`" `) || !strings.Contains(n, `UnassocFile "`+ty.Ext+`" `) {
			t.Errorf("the Windows installer does not register or remove .%s", ty.Ext)
		}
	}
}

// Updates install themselves: Windows through a scheduled task that runs as the system, Linux through a systemd timer that the installer script turns on.
func TestBackgroundUpdatesAreInstalled(t *testing.T) {
	n := read(t, "windows/halyard.nsi")
	for _, want := range []string{`schtasks /Create /F /TN "Halyard Update"`, `/RU SYSTEM`, `halyardctl.exe\" self-update`, `schtasks /Delete /F /TN "Halyard Update"`, `StepAside "halyard.exe"`} {
		if !strings.Contains(n, want) {
			t.Errorf("the Windows installer does not carry %q", want)
		}
	}
	s := read(t, "install.sh")
	for _, want := range []string{"/usr/share/halyard/installer", "halyard-update.timer", "ExecStart=/usr/bin/halyardctl self-update", "systemctl enable --now halyard-update.timer"} {
		if !strings.Contains(s, want) {
			t.Errorf("install.sh does not carry %q", want)
		}
	}
}
