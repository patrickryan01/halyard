//go:build linux

package localfs

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// trash follows the freedesktop.org Trash specification: gio does it when the desktop has it, and otherwise a file on the home drive moves
// to ~/.local/share/Trash with its .trashinfo. A file on another drive with no trash of its own is refused.
func trash(p string) error {
	if g, err := exec.LookPath("gio"); err == nil {
		if out, err := exec.Command(g, "trash", "--", p).CombinedOutput(); err == nil {
			return nil
		} else if !strings.Contains(string(out), "Unable") && !strings.Contains(string(out), "not supported") {
			return fmt.Errorf("the trash said: %s", strings.TrimSpace(string(out)))
		}
	}
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return ErrNoTrash
		}
		home = filepath.Join(h, ".local", "share")
	}
	files, info := filepath.Join(home, "Trash", "files"), filepath.Join(home, "Trash", "info")
	if err := os.MkdirAll(files, 0o700); err != nil {
		return ErrNoTrash
	}
	if err := os.MkdirAll(info, 0o700); err != nil {
		return ErrNoTrash
	}
	name := filepath.Base(p)
	for i := 0; ; i++ {
		n := name
		if i > 0 {
			n = fmt.Sprintf("%s.%d", name, i)
		}
		f, err := os.OpenFile(filepath.Join(info, n+".trashinfo"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if os.IsExist(err) {
				continue
			}
			return ErrNoTrash
		}
		_, werr := fmt.Fprintf(f, "[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: p}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
		f.Close()
		if werr != nil {
			os.Remove(f.Name())
			return ErrNoTrash
		}
		if err := os.Rename(p, filepath.Join(files, n)); err != nil {
			os.Remove(f.Name())
			return ErrNoTrash // another drive: a rename cannot cross it, and copying then removing would be a delete
		}
		return nil
	}
}
