package core

import "unicode/utf8"

// Placing is where an entry goes: the name of a group, or "" for none.
type Placing struct{ Name, Group string }

// Places is the group each entry of dir is in; "" for none, as for a file under
// its type.
func Places(dir string, entries []Entry, c *Config) map[string]string {
	at := map[string]string{}
	for _, g := range Resolve(dir, entries, c, false) {
		for _, i := range g.Items {
			if i.Source.Grouped() {
				at[i.Name] = g.Name
			}
		}
	}
	return at
}

// Arrange puts entries of dir where to says, all in one write. Those that are
// there already are not written down, unless the other moves would take them away:
// a group by prefix ends when too few are left. When a name comes twice, the first
// counts.
func Arrange(store Store, dir string, to []Placing) error {
	entries, err := Scan(dir, true)
	if err != nil {
		return err
	}
	c, err := Load(store.File)
	if err != nil {
		return err
	}
	there := map[string]bool{}
	for _, e := range entries {
		there[e.Name] = true
	}
	var wanted []Placing
	seen := map[string]bool{}
	for _, p := range to {
		switch {
		case !there[p.Name]:
			return Fail("no-item", "item", p.Name)
		case !utf8.ValidString(p.Name):
			return Fail("item-name", "item", p.Name)
		case seen[p.Name]:
			continue
		case p.Group == Ungrouped:
			p.Group = ""
		}
		seen[p.Name] = true
		wanted = append(wanted, p)
	}

	// How much has to be written about an entry: 0 nothing, 1 its group, or that
	// it is in none of the lists; 2 also that rules leave it alone.
	need := map[string]int{}
	change := func(l lists) error {
		var out []string
		for _, p := range wanted {
			if need[p.Name] > 0 {
				out = append(out, p.Name)
			}
		}
		if err := l.takeOut(out); err != nil {
			return err
		}
		for _, p := range wanted {
			if need[p.Name] > 1 || need[p.Name] == 1 && p.Group != "" {
				if err := l.put(p.Group, []string{p.Name}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	// One move can change what a rule does with others, so look again after each
	// round. It ends: need only grows, and at its most an entry is where it should be.
	for {
		after, err := c.changed(dir, change)
		if err != nil {
			return err
		}
		at, right := Places(dir, entries, after), true
		for _, p := range wanted {
			if at[p.Name] != p.Group {
				if need[p.Name] > 1 { // cannot be, but must never go round for ever
					return Fail("config-shape", "file", Short(store.File))
				}
				need[p.Name]++
				right = false
			}
		}
		if right {
			break
		}
	}
	if len(need) == 0 {
		return nil
	}
	return store.edit(dir, change)
}
