package packaging

import (
	"github.com/patrickryan01/halyard/internal/brand"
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

// The window's icon on Windows is loaded by the number 3 (the window library asks for that number), and the process, the Start menu
// shortcut and the toasts all carry the one application id the program also sets on itself.
func TestWindowsIconIsWiredEverywhere(t *testing.T) {
	r := read(t, "windows/winres.sh")
	if !strings.Contains(r, `"RT_GROUP_ICON": { "#3"`) {
		t.Error(`winres.sh must number the icon group 3 ("#3"), the number Wails loads the window icon by; a named group is never found`)
	}
	n := read(t, "windows/halyard.nsi")
	if !strings.Contains(n, `!define APPID "`+brand.ID+`"`) {
		t.Errorf("the installer's application id must be %s", brand.ID)
	}
	for _, want := range []string{`set-appid.ps1`, `${APP}.lnk" -AppId "${APPID}"`, `$DESKTOP\${APP}.lnk" -AppId`, `ApplicationName" "${APP}"`, `ApplicationIcon" "$INSTDIR\halyard.exe,0"`} {
		if !strings.Contains(n, want) {
			t.Errorf("the Windows installer does not carry %q", want)
		}
	}
}

// A dock matches the window to the launcher entry by name: the entry's StartupWMClass is the program name the window reports, and every
// package installs the icon at the sizes a dock and a window bar ask for.
func TestLinuxLauncherMatchesTheWindow(t *testing.T) {
	d := read(t, "common/halyard.desktop")
	if !strings.Contains(d, "StartupWMClass="+brand.Slug+"\n") || !strings.Contains(d, "Icon="+brand.Slug+"\n") {
		t.Errorf("the desktop entry needs Icon=%s and StartupWMClass=%s", brand.Slug, brand.Slug)
	}
	for _, f := range []string{"deb/build-deb.sh", "rpm/halyard.spec", "arch/PKGBUILD"} {
		s := read(t, f)
		for _, n := range []string{"16", "32", "48", "64", "128", "256", "512"} {
			if !strings.Contains(s, "halyard-"+n+".png") {
				t.Errorf("%s does not install the %sx%s icon", f, n, n)
			}
		}
	}
}

// The tag workflow builds the Windows programs itself, so it has to write the icon and version resources before it compiles them, exactly as
// packaging/build.sh does. Releases 1.0.16 to 1.0.19 left this step out and shipped programs with no icon and no file description.
func TestReleaseWorkflowWritesTheWindowsResources(t *testing.T) {
	b, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	w := string(b)
	res := strings.Index(w, `sh packaging/windows/winres.sh "$V"`)
	build := strings.Index(w, "-o bin-win/halyard.exe")
	if res < 0 {
		t.Fatal("release.yml never runs packaging/windows/winres.sh, so the Windows programs ship with no icon and no file description")
	}
	if build < 0 || res > build {
		t.Error("release.yml must run winres.sh before it compiles bin-win/halyard.exe, or the resources are not linked in")
	}
}

// The Mac app claims the same files as every other package, and the mailto links.
func TestMacInfoPlistClaimsWhatHalyardOpens(t *testing.T) {
	p := read(t, "macos/Info.plist.in")
	for _, want := range []string{"<string>mailto</string>", "ai.embernet.halyard", "@VERSION@"} {
		if !strings.Contains(p, want) {
			t.Errorf("the Mac Info.plist does not carry %q", want)
		}
	}
	for _, ty := range defaultapp.Types {
		if !strings.Contains(p, "<string>"+ty.Ext+"</string>") {
			t.Errorf("the Mac Info.plist does not list .%s", ty.Ext)
		}
	}
	if b := read(t, "macos/build.sh"); !strings.Contains(b, "halyardctl") || !strings.Contains(b, "lipo -create") {
		t.Error("the Mac build does not ship the command line or build both architectures")
	}
}

// The one line installer adds an update timer and a marker no package owns, so removing the package has to take them, and an upgrade has to keep them.
func TestRemovingThePackageTakesTheUpdateTimer(t *testing.T) {
	for _, f := range []string{"deb/build-deb.sh", "rpm/halyard.spec", "arch/halyard.install"} {
		s := read(t, f)
		for _, w := range []string{"halyard-update.timer", "halyard-update.service", "/usr/share/halyard"} {
			if !strings.Contains(s, w) {
				t.Errorf("%s does not clean up %s on removal", f, w)
			}
		}
	}
	if !strings.Contains(read(t, "rpm/halyard.spec"), `[ "$1" -eq 0 ]`) {
		t.Error("the rpm cleanup runs on an upgrade")
	}
	if !strings.Contains(read(t, "deb/build-deb.sh"), "remove|purge)") {
		t.Error("the deb cleanup runs on an upgrade")
	}
	if !strings.Contains(read(t, "arch/PKGBUILD"), "install=halyard.install") {
		t.Error("the Arch package does not use its install script")
	}
}
