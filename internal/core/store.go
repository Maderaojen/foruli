package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"github.com/gofrs/flock"
)

// Store changes groups.toml. Only the lines of the lists that change are
// rewritten; every other line, comments included, stays as it is.
type Store struct {
	File string
	// Changed, if set, is told the whole text before and after each change, so
	// that Restore can take it back.
	Changed func(before, after string)
}

// Restore puts before back, unless the file has changed since after.
func (s Store) Restore(before, after string) error { return s.replace(after, before, "undo-changed") }

// Replace makes the whole text to, unless it is no longer from.
func (s Store) Replace(from, to string) error { return s.replace(from, to, "draft-changed") }

func (s Store) replace(from, to, changed string) error {
	return s.rewrite(func(old string) (string, error) {
		if old != from {
			return "", Fail(changed, "file", Short(s.File))
		}
		if _, err := Parse(to); err != nil {
			return "", err.with("file", Short(s.File))
		}
		return to, nil
	})
}

// Text is the whole text of the file, or what a new one starts with.
func (s Store) Text() (string, error) {
	text, err := os.ReadFile(s.File)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return newText, nil
	case err != nil:
		return "", Fail("config-read", "file", Short(s.File), "reason", reason(err))
	}
	return string(text), nil
}

var newText = fmt.Sprintf("version = %d\n", ConfigVersion)

// RenameGroup gives a group of dir another name. items are all it shows: those
// that a rule put there are written down, or they would not come along.
func (s Store) RenameGroup(dir, from, to string, items []string) error {
	return s.edit(dir, func(l lists) error {
		l.rename(from, to)
		return l.put(to, items)
	})
}

// MoveGroup puts a group of dir right before another one, or right after it.
func (s Store) MoveGroup(dir, name, other string, after bool) error {
	return s.edit(dir, func(l lists) error { return l.move(name, other, after) })
}

// Add puts items of dir in group, taking them out of any other.
func (s Store) Add(dir, group string, items []string) error {
	return s.edit(dir, func(l lists) error {
		if err := l.takeOut(items); err != nil {
			return err
		}
		return l.put(group, items)
	})
}

// Remove takes items of dir out of their groups. keepOut are those a rule
// would group again: they are recorded, so they stay out.
func (s Store) Remove(dir string, items, keepOut []string) error {
	return s.edit(dir, func(l lists) error {
		if err := l.takeOut(items); err != nil {
			return err
		}
		return l.put("", keepOut)
	})
}

// Pin puts items of dir among its pins, or takes them out. They stay in their
// groups.
func (s Store) Pin(dir string, items []string, on bool) error {
	return s.edit(dir, func(l lists) error { return l.pin(items, on) })
}

// ClosePins remembers whether the pins of dir show only their heading.
func (s Store) ClosePins(dir string, closed bool) error {
	return s.edit(dir, func(l lists) error { l.closePins(closed); return nil })
}

// lists is one folder's groups and pins. A change is made twice: to the text,
// and to what the text means. When they then disagree, the text was written in a
// way the editor does not know, and the file is left alone.
type lists interface {
	takeOut(items []string) error           // of every group
	put(group string, items []string) error // group "" is for ungrouped
	rename(from, to string)                 // nothing without such a group
	move(name, other string, after bool) error
	pin(items []string, on bool) error
	closePins(closed bool)
}

func (s Store) edit(dir string, change func(lists) error) error {
	if !utf8.ValidString(dir) {
		return Fail("item-name", "item", Short(dir))
	}
	return s.rewrite(func(old string) (string, error) {
		now, fail := Parse(old)
		if fail != nil {
			return "", fail.with("file", Short(s.File))
		}
		shape := Fail("config-shape", "file", Short(s.File))
		if !editable(old) {
			return "", shape
		}
		want, err := now.changed(dir, change)
		if err != nil {
			return "", shape
		}

		// The editor knows neither the mark some Windows programs put first nor
		// their line ends.
		plain, marked := strings.CutPrefix(old, "\ufeff")
		windows := strings.Contains(plain, "\r\n") && strings.Count(plain, "\r\n") == strings.Count(plain, "\n")
		if windows {
			plain = strings.ReplaceAll(plain, "\r\n", "\n")
		}
		lines, err := readScope(plain, dir)
		if err != nil || change(lines) != nil {
			return "", shape
		}
		text := lines.written()
		if windows {
			text = strings.ReplaceAll(text, "\n", "\r\n")
		}
		if marked {
			text = "\ufeff" + text
		}
		if got, err := Parse(text); err != nil || !got.same(want) {
			return "", shape
		}
		return text, nil
	})
}

// editable: the reader takes keys in any capitals and strings over several
// lines; the editor would miss the one and miscount lines at the other.
func editable(text string) bool {
	if strings.Contains(text, "'''") || strings.Contains(text, `"""`) {
		return false
	}
	meta, err := toml.Decode(text, new(map[string]any))
	return err == nil && !slices.ContainsFunc(meta.Keys(), func(key toml.Key) bool {
		setting := strings.Join(key[:min(len(key), 2)], ".") // below that are a person's names
		return setting != strings.ToLower(setting)
	})
}

// rewrite replaces the text of the file, all of it or nothing.
func (s Store) rewrite(change func(old string) (string, error)) error {
	if s.File == "" {
		return Fail("no-home")
	}
	failed := func(err error) error {
		return Fail("config-write", "file", Short(s.File), "reason", reason(err))
	}
	file := linked(s.File)
	folder := filepath.Dir(file)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return failed(err)
	}

	// One writer at a time.
	lock := flock.New(filepath.Join(folder, ".groups.toml.lock"))
	if err := lock.Lock(); err != nil {
		return failed(err)
	}
	defer lock.Unlock()

	mode := fs.FileMode(0o644)
	old, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		old = []byte(newText)
	case err != nil:
		return failed(err)
	default:
		if info, err := os.Stat(file); err == nil {
			mode = info.Mode().Perm()
		}
	}
	text, err := change(string(old))
	if err != nil {
		return err
	}

	if err := WriteFile(file, []byte(text), mode); err != nil {
		return failed(err)
	}
	if s.Changed != nil && text != string(old) {
		s.Changed(string(old), text)
	}
	return nil
}
