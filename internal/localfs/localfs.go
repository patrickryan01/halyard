// Package localfs is Files on this computer. The person picks folders (roots); everything else is a path inside one of them, written
// "folder id" plus a slash separated path that never starts with a slash and never has "..". Every operation goes through os.Root, so a
// crafted name, a ".." or a symlink that points out of the folder is refused by the operating system's own lookup, not by string checks alone.
// Deleting always goes to the system trash, and where a drive has none the delete is refused: nothing here removes a file for good.
package localfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Root is a folder the person chose to show.
type Root struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// Entry is one row of a folder listing.
type Entry struct {
	Name string    `json:"name"`
	Dir  bool      `json:"dir"`
	Size int64     `json:"size"`
	Mod  time.Time `json:"mod"`
	Link bool      `json:"link,omitempty"` // a symlink; it opens only when it points inside the folder
	// Blocked is a link that points outside the folder (or nowhere): it is listed so nothing hides, and nothing can be done to it from here.
	Blocked bool   `json:"blocked,omitempty"`
	Kind    string `json:"kind"` // doc, sheet, deck, pdf, image, text or file
}

// Hit is one search result: the path inside the folder and what it is.
type Hit struct {
	Path string `json:"path"`
	Entry
}

var (
	ErrNoRoot   = errors.New("That folder is not on the list. Add it first.")
	ErrOutside  = errors.New("That path is outside the folder you picked.")
	ErrBadName  = errors.New("That name cannot be used. Leave out slashes and use a plain name.")
	ErrExists   = errors.New("Something with that name is already there.")
	ErrNoTrash  = errors.New("This drive has no trash, so Halyard will not delete there. Move the file to a drive that does, or delete it yourself.")
	ErrTooLarge = errors.New("That file is too large to open here.")
)

// MaxRead is the biggest file read into memory in one go.
const MaxRead = 256 << 20

// FS answers for the folders in Roots, which is read on every call so a folder the person adds or removes takes effect at once.
type FS struct{ Roots func() []Root }

func (f *FS) root(id string) (*os.Root, Root, error) {
	for _, r := range f.Roots() {
		if r.ID == id {
			rt, err := os.OpenRoot(r.Path)
			if err != nil {
				return nil, r, fmt.Errorf("Halyard cannot open %s: %w", r.Name, userErr(err))
			}
			return rt, r, nil
		}
	}
	return nil, Root{}, ErrNoRoot
}

// userErr turns an operating system error into words a person reads; permission errors say so, because the person's own account is the limit.
func userErr(err error) error {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return errors.New("your account is not allowed to do that here")
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("it is not there any more")
	case errors.Is(err, fs.ErrExist):
		return ErrExists
	}
	return err
}

// Rel checks a path from the window and returns it in the operating system's form, "." for the folder itself. It refuses a path with
// "..", a leading slash, a backslash, a drive letter, a NUL or any control character.
func Rel(p string) (string, error) {
	if p == "" || p == "." {
		return ".", nil
	}
	if strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00") || !utf8.ValidString(p) {
		return "", ErrOutside
	}
	var parts []string
	for _, s := range strings.Split(p, "/") {
		switch s {
		case "", ".":
			continue
		case "..":
			return "", ErrOutside
		}
		if err := checkName(s); err != nil {
			return "", ErrOutside
		}
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return ".", nil
	}
	return filepath.Join(parts...), nil
}

func checkName(n string) error {
	if n == "" || n == "." || n == ".." || len(n) > 255 || !utf8.ValidString(n) {
		return ErrBadName
	}
	for _, r := range n {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' || r == 0 {
			return ErrBadName
		}
		if runtime.GOOS == "windows" && strings.ContainsRune(`<>:"|?*`, r) {
			return ErrBadName
		}
	}
	if runtime.GOOS == "windows" && (strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ")) {
		return ErrBadName
	}
	return nil
}

// ValidName says whether n is one plain file or folder name.
func ValidName(n string) error { return checkName(n) }

// Kind says what a file is by its name.
func Kind(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".docx", ".doc", ".odt", ".rtf", ".md", ".markdown":
		return "doc"
	case ".xlsx", ".xls", ".ods", ".csv", ".tsv":
		return "sheet"
	case ".pptx", ".ppt", ".odp":
		return "deck"
	case ".pdf":
		return "pdf"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp":
		return "image"
	case ".txt", ".log", ".json", ".xml", ".yaml", ".yml", ".ini", ".conf":
		return "text"
	}
	return "file"
}

func entryOf(rt *os.Root, dir string, d fs.DirEntry) Entry {
	e := Entry{Name: d.Name(), Dir: d.IsDir(), Kind: "file"}
	if d.Type()&fs.ModeSymlink != 0 {
		e.Link = true
		// what a link points at counts only if it resolves inside the folder; Stat through the root says so
		if fi, err := rt.Stat(filepath.Join(dir, d.Name())); err == nil {
			e.Dir, e.Size, e.Mod = fi.IsDir(), fi.Size(), fi.ModTime()
		} else {
			e.Blocked = true
		}
	} else if fi, err := d.Info(); err == nil {
		e.Size, e.Mod = fi.Size(), fi.ModTime()
	}
	if e.Dir {
		e.Kind, e.Size = "folder", 0
	} else {
		e.Kind = Kind(e.Name)
	}
	return e
}

// List reads a folder: folders first, then files, each by name.
func (f *FS) List(rootID, rel string) ([]Entry, error) {
	rt, _, err := f.root(rootID)
	if err != nil {
		return nil, err
	}
	defer rt.Close()
	r, err := Rel(rel)
	if err != nil {
		return nil, err
	}
	dir, err := rt.Open(r)
	if err != nil {
		return nil, userErr(err)
	}
	defer dir.Close()
	ds, err := dir.ReadDir(-1)
	if err != nil {
		return nil, userErr(err)
	}
	out := make([]Entry, 0, len(ds))
	for _, d := range ds {
		out = append(out, entryOf(rt, r, d))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// Search looks for q in the names under a folder, never following a link out, and stops at limit results or when ctx ends.
func (f *FS) Search(ctx context.Context, rootID, rel, q string, limit int) ([]Hit, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil, errors.New("Type something to look for.")
	}
	rt, _, err := f.root(rootID)
	if err != nil {
		return nil, err
	}
	defer rt.Close()
	r, err := Rel(rel)
	if err != nil {
		return nil, err
	}
	var out []Hit
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if ctx.Err() != nil || len(out) >= limit || depth > 12 {
			return
		}
		d, err := rt.Open(dir)
		if err != nil {
			return
		}
		ds, _ := d.ReadDir(-1)
		d.Close()
		for _, e := range ds {
			if ctx.Err() != nil || len(out) >= limit {
				return
			}
			p := filepath.Join(dir, e.Name())
			if strings.Contains(strings.ToLower(e.Name()), q) {
				out = append(out, Hit{Path: filepath.ToSlash(p), Entry: entryOf(rt, dir, e)})
			}
			if e.IsDir() && e.Type()&fs.ModeSymlink == 0 {
				walk(p, depth+1)
			}
		}
	}
	walk(r, 0)
	return out, nil
}

// Read returns a file's bytes, up to MaxRead.
func (f *FS) Read(rootID, rel string) ([]byte, fs.FileInfo, error) {
	rt, _, err := f.root(rootID)
	if err != nil {
		return nil, nil, err
	}
	defer rt.Close()
	r, err := Rel(rel)
	if err != nil || r == "." {
		return nil, nil, ErrOutside
	}
	fh, err := rt.Open(r)
	if err != nil {
		return nil, nil, userErr(err)
	}
	defer fh.Close()
	fi, err := fh.Stat()
	if err != nil {
		return nil, nil, userErr(err)
	}
	if fi.IsDir() {
		return nil, nil, errors.New("That is a folder.")
	}
	if fi.Size() > MaxRead {
		return nil, nil, ErrTooLarge
	}
	b, err := io.ReadAll(io.LimitReader(fh, MaxRead+1))
	if err != nil {
		return nil, nil, userErr(err)
	}
	return b, fi, nil
}

// Write replaces an existing file with data, in place: the new bytes go to a temporary file beside it and are renamed over it, so a failure
// leaves the old file whole. The file keeps its permissions. A name that is not there yet is created by Create, never by Write.
func (f *FS) Write(rootID, rel string, data []byte) error {
	rt, _, err := f.root(rootID)
	if err != nil {
		return err
	}
	defer rt.Close()
	r, err := Rel(rel)
	if err != nil || r == "." {
		return ErrOutside
	}
	old, err := rt.Lstat(r)
	if err != nil {
		return userErr(err)
	}
	if old.IsDir() {
		return errors.New("That is a folder.")
	}
	// a link is written through to the file it points at, inside the folder; the check is the root's own Stat
	if old.Mode()&fs.ModeSymlink != 0 {
		if _, err := rt.Stat(r); err != nil {
			return ErrOutside
		}
		return errors.New("That is a link. Open the file it points to instead.")
	}
	tmp := filepath.Join(filepath.Dir(r), "."+filepath.Base(r)+".halyard-"+fmt.Sprint(time.Now().UnixNano()))
	fh, err := rt.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, old.Mode().Perm())
	if err != nil {
		return userErr(err)
	}
	if _, err := fh.Write(data); err != nil {
		fh.Close()
		rt.Remove(tmp)
		return userErr(err)
	}
	if err := fh.Sync(); err != nil {
		fh.Close()
		rt.Remove(tmp)
		return userErr(err)
	}
	if err := fh.Close(); err != nil {
		rt.Remove(tmp)
		return userErr(err)
	}
	if err := rt.Rename(tmp, r); err != nil {
		rt.Remove(tmp)
		return userErr(err)
	}
	return nil
}

// Create makes a new file in a folder. It never replaces: a name already in use is an error.
func (f *FS) Create(rootID, dirRel, name string, data []byte) (string, error) {
	rt, _, err := f.root(rootID)
	if err != nil {
		return "", err
	}
	defer rt.Close()
	d, err := Rel(dirRel)
	if err != nil {
		return "", err
	}
	if err := checkName(name); err != nil {
		return "", err
	}
	p := filepath.Join(d, name)
	fh, err := rt.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", userErr(err)
	}
	if _, err := fh.Write(data); err != nil {
		fh.Close()
		rt.Remove(p)
		return "", userErr(err)
	}
	if err := fh.Close(); err != nil {
		rt.Remove(p)
		return "", userErr(err)
	}
	return filepath.ToSlash(p), nil
}

// Mkdir makes a new folder inside a folder.
func (f *FS) Mkdir(rootID, dirRel, name string) (string, error) {
	rt, _, err := f.root(rootID)
	if err != nil {
		return "", err
	}
	defer rt.Close()
	d, err := Rel(dirRel)
	if err != nil {
		return "", err
	}
	if err := checkName(name); err != nil {
		return "", err
	}
	p := filepath.Join(d, name)
	if err := rt.Mkdir(p, 0o755); err != nil {
		return "", userErr(err)
	}
	return filepath.ToSlash(p), nil
}

// Rename gives a file or folder a new name in the same folder. It never replaces.
func (f *FS) Rename(rootID, rel, newName string) (string, error) {
	if err := checkName(newName); err != nil {
		return "", err
	}
	r, err := Rel(rel)
	if err != nil || r == "." {
		return "", ErrOutside
	}
	return f.moveWithin(rootID, r, filepath.Join(filepath.Dir(r), newName))
}

// Move puts a file or folder in another folder of the same root. It never replaces.
func (f *FS) Move(rootID, rel, destDirRel string) (string, error) {
	r, err := Rel(rel)
	if err != nil || r == "." {
		return "", ErrOutside
	}
	d, err := Rel(destDirRel)
	if err != nil {
		return "", err
	}
	// a folder moved into itself would vanish into its own tree
	if fi := filepath.Join(d, "x"); strings.HasPrefix(fi+string(filepath.Separator), r+string(filepath.Separator)) && d != "." {
		return "", errors.New("A folder cannot go inside itself.")
	}
	return f.moveWithin(rootID, r, filepath.Join(d, filepath.Base(r)))
}

func (f *FS) moveWithin(rootID, from, to string) (string, error) {
	rt, _, err := f.root(rootID)
	if err != nil {
		return "", err
	}
	defer rt.Close()
	if from == to {
		return filepath.ToSlash(to), nil
	}
	if _, err := rt.Lstat(to); err == nil {
		return "", ErrExists
	}
	if err := rt.Rename(from, to); err != nil {
		return "", userErr(err)
	}
	return filepath.ToSlash(to), nil
}

// Trash moves a file or folder to the system trash. Where there is no trash for the drive it refuses; nothing is ever removed for good.
func (f *FS) Trash(rootID, rel string) error {
	rt, r0, err := f.root(rootID)
	if err != nil {
		return err
	}
	defer rt.Close()
	r, err := Rel(rel)
	if err != nil || r == "." {
		return ErrOutside
	}
	if _, err := rt.Lstat(r); err != nil {
		return userErr(err)
	}
	// the parent folder, resolved the operating system's way, has to still be inside the root: the trash call works on a plain path
	base, err := filepath.EvalSymlinks(r0.Path)
	if err != nil {
		return userErr(err)
	}
	parent, err := filepath.EvalSymlinks(filepath.Join(base, filepath.Dir(r)))
	if err != nil {
		return userErr(err)
	}
	if parent != base && !strings.HasPrefix(parent, base+string(filepath.Separator)) {
		return ErrOutside
	}
	return trash(filepath.Join(parent, filepath.Base(r)))
}

// Abs proves that rel is a file or folder inside the root (a link must resolve inside it) and returns its full path for a program that
// works on paths, such as the editors. Nothing is opened here.
func (f *FS) Abs(rootID, rel string) (string, error) {
	rt, r0, err := f.root(rootID)
	if err != nil {
		return "", err
	}
	defer rt.Close()
	r, err := Rel(rel)
	if err != nil || r == "." {
		return "", ErrOutside
	}
	fi, err := rt.Stat(r)
	if err != nil {
		return "", userErr(err)
	}
	if fi.IsDir() {
		return "", errors.New("That is a folder.")
	}
	base, err := filepath.EvalSymlinks(r0.Path)
	if err != nil {
		return "", userErr(err)
	}
	return filepath.Join(base, r), nil
}
