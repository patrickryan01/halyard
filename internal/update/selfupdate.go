package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Config is the optional file only an administrator can write (C:\ProgramData\Halyard\update.json on Windows, /etc/halyard/update.json
// on Linux). Feed points the background update at another release feed, such as a company mirror. The program never reads it from
// anything a person without those rights can change.
type Config struct {
	Feed string `json:"feed"`
}

// ConfigPath is where Config lives on this system.
func ConfigPath(goos string) string {
	if goos == "windows" {
		return filepath.Join(os.Getenv("ProgramData"), "Halyard", "update.json")
	}
	return "/etc/halyard/update.json"
}

// Runner starts a program and waits for it. Tests replace it.
type Runner func(name string, args ...string) ([]byte, error)

func run(name string, args ...string) ([]byte, error) {
	c := exec.Command(name, args...)
	return c.CombinedOutput()
}

// VerifySigner checks that a Windows installer is signed and that the signer is Fireball's code signing certificate. A signature that
// is intact but chains to a root this machine does not know (the certificate is self-signed) passes only for the pinned thumbprint; a
// changed file, an unsigned file or any other signer is refused.
func VerifySigner(path string, r Runner) error {
	script := `$s = Get-AuthenticodeSignature -LiteralPath $args[0]; Write-Output ($s.Status.ToString() + ' ' + $(if ($s.SignerCertificate) { $s.SignerCertificate.Thumbprint } else { 'none' }))`
	out, err := r("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", "& { "+script+" }", path)
	if err != nil {
		return fmt.Errorf("could not check the installer's signature: %w", err)
	}
	f := strings.Fields(strings.TrimSpace(string(out)))
	if len(f) != 2 {
		return fmt.Errorf("could not read the installer's signature (%s)", strings.TrimSpace(string(out)))
	}
	status, thumb := f[0], strings.ToUpper(f[1])
	switch status {
	case "Valid", "UnknownError", "NotTrusted":
	default:
		return fmt.Errorf("the installer's signature is %s, so it was not run", status)
	}
	if thumb != Thumbprint {
		return fmt.Errorf("the installer is not signed by Fireball Industries (%s), so it was not run", thumb)
	}
	return nil
}

func linuxInstaller(fam string, have func(string) bool) []string {
	switch fam {
	case "arch":
		return []string{"pacman", "-U", "--noconfirm", "--needed"}
	case "deb":
		return []string{"apt-get", "install", "-y"}
	}
	switch {
	case have("transactional-update"):
		return []string{"transactional-update", "-n", "pkg", "install"}
	case have("zypper"):
		return []string{"zypper", "--non-interactive", "--no-gpg-checks", "install"}
	}
	return []string{"dnf", "install", "-y"}
}

// SelfUpdate is what the background task runs: it looks for a newer release, downloads it, checks it, and installs it, so the next
// time Halyard opens it is the new version. It returns the version it installed, or "" when there was nothing to do. It needs the
// rights to install software, which the Windows scheduled task (system) and the Linux systemd timer (root) have.
func SelfUpdate(ctx context.Context, current, goos string, r Runner, log io.Writer) (string, error) {
	if r == nil {
		r = run
	}
	if b, err := os.ReadFile(ConfigPath(goos)); err == nil {
		var c Config
		if json.Unmarshal(b, &c) == nil && c.Feed != "" {
			API = c.Feed
		}
	}
	in, err := Check(ctx, current, goos)
	if err != nil {
		return "", err
	}
	if in.Managed {
		fmt.Fprintln(log, in.Statement)
		return "", nil
	}
	if !in.Newer {
		fmt.Fprintf(log, "Halyard %s is the newest version.\n", in.Current)
		return "", nil
	}
	dir := ""
	if goos == "windows" {
		dir, err = os.MkdirTemp("", "halyard-update-")
	} else {
		if err = os.MkdirAll("/var/lib/halyard", 0o755); err == nil {
			dir, err = os.MkdirTemp("/var/lib/halyard", "update-")
		}
	}
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	fmt.Fprintf(log, "Downloading Halyard %s (%s)\n", in.Latest, in.File)
	p, err := Download(ctx, in, dir)
	if err != nil {
		return "", err
	}
	fmt.Fprintln(log, "The download matches the release hash.")
	if goos == "windows" {
		if err := VerifySigner(p, r); err != nil {
			return "", err
		}
		fmt.Fprintln(log, "The installer is signed by Fireball Industries.")
		if out, err := r(p, "/S"); err != nil {
			return "", fmt.Errorf("the installer failed: %w: %s", err, strings.TrimSpace(string(out)))
		}
	} else {
		if err := os.Chmod(dir, 0o755); err != nil || os.Chmod(p, 0o644) != nil {
			return "", errors.New("could not prepare the package")
		}
		cmd := linuxInstaller(family(), func(n string) bool { _, err := exec.LookPath(n); return err == nil })
		if out, err := r(cmd[0], append(cmd[1:], p)...); err != nil {
			return "", fmt.Errorf("%s failed: %w: %s", cmd[0], err, strings.TrimSpace(string(out)))
		}
	}
	fmt.Fprintf(log, "Halyard %s is installed. It starts the next time Halyard opens.\n", in.Latest)
	return in.Latest, nil
}

// SelfUpdateHere is SelfUpdate for the running program.
func SelfUpdateHere(ctx context.Context, current string, log io.Writer) (string, error) {
	return SelfUpdate(ctx, current, runtime.GOOS, nil, log)
}
