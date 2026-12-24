package core

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// linked is the file that a link stands for, so that is replaced and not the
// link. It need not be there yet.
func linked(file string) string {
	at := file
	for range 40 { // links can go in circles
		if real, err := filepath.EvalSymlinks(at); err == nil {
			return real
		}
		to, err := os.Readlink(at)
		if err != nil {
			return at
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(Real(filepath.Dir(at)), to)
		}
		at = to
	}
	return file
}

// WriteFile replaces a file, all of it or nothing.
func WriteFile(file string, text []byte, mode fs.FileMode) error {
	file = linked(file)
	folder := filepath.Dir(file)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(folder, ".foruli-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.Write(text)
	err = errors.Join(err, temporary.Chmod(mode), temporary.Sync(), temporary.Close())
	if err != nil {
		return err
	}
	return os.Rename(temporary.Name(), file)
}
