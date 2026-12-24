package core

import (
	"slices"
	"strings"
)

// ShowOptions is which entries to show.
type ShowOptions struct {
	Hidden  bool            // also those that start with a dot
	Folders bool            // no files
	Missing bool            // also what is in a group but no longer on disk
	Keep    map[string]bool // shown even when hidden
}

// Show is what one sees of dir: its groups, and its pins or nil. all is every
// entry there is, so that one left out is not taken for missing. closed is
// whether the pins show only their heading.
func Show(dir string, all []Entry, c *Config, o ShowOptions) (groups []Group, pins *Group, closed bool) {
	there := map[string]bool{}
	var visible []Entry
	for _, e := range all {
		there[e.Name] = true
		if (o.Hidden || o.Keep[e.Name] || !strings.HasPrefix(e.Name, ".")) && !(o.Folders && e.Kind == File) {
			visible = append(visible, e)
		}
	}
	for _, g := range Resolve(dir, visible, c, o.Missing) {
		g.Items = slices.DeleteFunc(g.Items, func(i Item) bool { return i.Kind == Missing && there[i.Name] })
		if len(g.Items) > 0 {
			groups = append(groups, g)
		}
	}
	found, closed, _ := Pins(dir, groups, c, o.Missing)
	if o.Folders {
		found.Items = slices.DeleteFunc(found.Items, func(i Item) bool { return i.Kind == File })
	}
	if len(found.Items) > 0 {
		pins = &found
	}
	return groups, pins, closed
}
