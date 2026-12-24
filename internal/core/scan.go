package core

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Kind is what an entry is. A link counts as what it points to.
type Kind int

const (
	Folder Kind = iota
	File
	BrokenLink
	Unreadable
	Missing // named in the configuration, not on disk
)

// Entry is one name in a folder.
type Entry struct {
	Name string
	Kind Kind
}

// Scan is the entries of one folder by name.
func Scan(dir string, hidden bool) ([]Entry, error) {
	found, err := os.ReadDir(dir)
	if err != nil {
		return nil, Fail("folder-read", "path", Short(dir), "reason", reason(err))
	}
	entries := make([]Entry, 0, len(found))
	for _, f := range found {
		if !hidden && strings.HasPrefix(f.Name(), ".") {
			continue
		}
		entries = append(entries, Entry{f.Name(), kindOf(dir, f)})
	}
	slices.SortStableFunc(entries, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Name, b.Name))
	})
	return entries, nil
}

func kindOf(dir string, f os.DirEntry) Kind {
	if f.IsDir() {
		return Folder
	}
	if !f.Type().IsRegular() {
		info, err := os.Stat(filepath.Join(dir, f.Name()))
		switch {
		case err != nil && f.Type()&os.ModeSymlink != 0:
			return BrokenLink
		case err != nil:
			return Unreadable
		case info.IsDir():
			return Folder
		}
	}
	return File
}

// CountFolders is how many folders are directly inside, or -1 when it cannot be read.
func CountFolders(dir string) int {
	entries, err := Scan(dir, true)
	if err != nil {
		return -1
	}
	n := 0
	for _, e := range entries {
		if e.Kind == Folder {
			n++
		}
	}
	return n
}
