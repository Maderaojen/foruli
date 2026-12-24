package core

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Pinned is the name of the group of pins. No group in a file can be called this.
const Pinned = "\x00pinned"

// Pins is the pinned entries of dir as a group, in the order they were pinned.
// They are also in their own groups: a pin is a shortcut. Those that groups does
// not have, such as hidden ones, are looked up. ok is false without pins.
func Pins(dir string, groups []Group, c *Config, showMissing bool) (pins Group, closed, ok bool) {
	scope := c.Scope(dir)
	if scope == nil {
		return Group{}, false, false
	}
	pins = Group{Name: Pinned, Source: FromPin}
	known := map[string]Item{}
	for _, g := range groups {
		for _, i := range g.Items {
			if i.Kind != Missing {
				known[i.Name] = i
			}
		}
	}
	for n, name := range scope.Pinned {
		if slices.Contains(scope.Pinned[:n], name) {
			continue
		}
		item, found := known[name]
		if !found {
			item = Item{Entry: Entry{name, Missing}}
			if info, err := os.Lstat(filepath.Join(dir, name)); err == nil {
				item.Kind = kindOf(dir, fs.FileInfoToDirEntry(info))
			}
		}
		if item.Kind != Missing || showMissing {
			pins.Items = append(pins.Items, item)
		}
	}
	return pins, scope.PinnedClosed, len(pins.Items) > 0
}
