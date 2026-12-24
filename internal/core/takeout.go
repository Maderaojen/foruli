package core

import (
	"slices"
	"strings"
)

// TakeOut takes names of dir out of their groups for good: what a lower rule
// would group again is recorded as ungrouped.
func TakeOut(store Store, c *Config, dir string, names []string) error {
	entries, err := Scan(dir, true)
	if err != nil {
		return err
	}
	grouped := func(c *Config) (own, joined map[string]bool) {
		own, joined = map[string]bool{}, map[string]bool{}
		for _, g := range Resolve(dir, entries, c, true) {
			for _, i := range g.Items {
				own[i.Name] = i.Source.Grouped()
				joined[i.Name] = g.Source.Grouped() && !own[i.Name]
			}
		}
		return own, joined
	}
	own, joined := grouped(c)
	var out []string
	for _, n := range names {
		if _, known := own[n]; !known {
			if disk, ok := OnDisk(dir, n); ok {
				n = disk
			}
		}
		switch {
		case own[n]:
			out = append(out, n)
		case joined[n]: // by its type, where it would be again
		case slices.ContainsFunc(entries, func(e Entry) bool { return e.Name == n }):
			return Fail("not-grouped", "item", n)
		default:
			return Fail("no-item", "item", n)
		}
	}
	if len(out) == 0 {
		return Fail("not-grouped", "item", strings.Join(names, ", "))
	}

	without, err := c.changed(dir, func(l lists) error { return l.takeOut(out) })
	if err != nil {
		return err
	}
	after, _ := grouped(without)
	var keepOut []string
	for _, n := range out {
		if after[n] {
			keepOut = append(keepOut, n)
		}
	}
	return store.Remove(dir, out, keepOut)
}
