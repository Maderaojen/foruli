package core

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

// ConfigFile is where groups.toml is, in a folder with the product's name, or "" when the system names no home folder.
func ConfigFile() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if runtime.GOOS == "windows" {
		base = os.Getenv("APPDATA")
	}
	if !filepath.IsAbs(base) {
		h := home()
		if h == "" || runtime.GOOS == "windows" {
			return ""
		}
		base = filepath.Join(h, ".config")
	}
	return filepath.Join(settle(filepath.Join(base, "lsgr"), filepath.Join(base, "foruli")), "groups.toml")
}

// settle moves the settings from where they were until 0.10, and says where they
// are: still the old folder when it cannot be moved. Nothing is ever merged or
// overwritten. It can go once nobody comes from 0.10 or before.
func settle(old, now string) string {
	exists := func(path string) bool { _, err := os.Lstat(path); return err == nil }
	if exists(now) || !exists(old) {
		return now
	}
	if err := os.Rename(old, now); err != nil && !exists(now) { // or another lsgr was faster
		return old
	}
	return now
}

// expand turns ~ and ~/x into a full path; anything else is unchanged.
func expand(path string) string {
	rest, ok := strings.CutPrefix(filepath.ToSlash(path), "~")
	h := home()
	if !ok || h == "" || (rest != "" && rest[0] != '/') {
		return path
	}
	return filepath.Join(h, filepath.FromSlash(rest))
}

// Real is the folder a path really is, so two spellings of it compare equal.
func Real(path string) string {
	path = expand(path)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// SameFolder reports whether path is dir, which Real gave. On a disk that takes
// Work and work for one folder Real keeps the spelling it got.
func SameFolder(path, dir string) bool {
	if Real(path) == dir {
		return true
	}
	a, errA := os.Stat(expand(path))
	b, errB := os.Stat(dir)
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// folderAt is which of paths is dir, or -1. "" is none.
func folderAt(paths []string, dir string) int {
	if i := slices.IndexFunc(paths, func(p string) bool { return p != "" && Real(p) == dir }); i >= 0 {
		return i
	}
	return slices.IndexFunc(paths, func(p string) bool { return p != "" && SameFolder(p, dir) })
}

// OnDisk is name as dir itself spells it: on some disks Shop and shop, or two
// ways to write é, are one entry. ok is false when there is none.
func OnDisk(dir, name string) (spelling string, ok bool) {
	info, err := os.Lstat(filepath.Join(dir, name))
	if err != nil {
		return "", false
	}
	found, _ := os.ReadDir(dir)
	names := make([]string, len(found))
	for i, f := range found {
		names[i] = f.Name()
	}
	return spelled(name, names, func(n string) bool {
		other, err := os.Lstat(filepath.Join(dir, n))
		return err == nil && os.SameFile(info, other)
	}), true
}

// spelled is which of names is the entry called name; same compares the entries.
// Two names can also be one file (hard links), so the most alike comes first.
func spelled(name string, names []string, same func(string) bool) string {
	if slices.Contains(names, name) {
		return name
	}
	found := name
	for _, n := range names {
		if same(n) {
			if strings.EqualFold(n, name) {
				return n
			}
			found = n
		}
	}
	return found
}

// Short is the spelling people know: ~/x under the home folder.
func Short(path string) string {
	h := home()
	if h == "" {
		return path
	}
	rel, err := filepath.Rel(Real(h), path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	if rel == "." {
		return "~"
	}
	return "~/" + filepath.ToSlash(rel)
}
