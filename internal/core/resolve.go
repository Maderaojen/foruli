package core

import (
	"cmp"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Source is why a group exists.
type Source int

const (
	FromScope Source = iota
	FromGlobal
	FromPrefix
	FromNothing
	FromType
	FromPin // see Pins
)

// Grouped reports whether being there is being in a group. Files under their
// type are not, and pins are only a second way to an entry.
func (s Source) Grouped() bool { return s == FromScope || s == FromGlobal || s == FromPrefix }

// Item is an entry in its group.
type Item struct {
	Entry
	Folded []Folded // folders shown as a note on this one (fold_suffixes)
	Source Source   // why it is there; its group can also exist for another reason
}

// Folded is a folder shown as a note. Label is its suffix without separator.
type Folded struct{ Name, Label string }

// Group is a heading and what is under it.
type Group struct {
	Name   string
	Source Source
	Items  []Item
}

type placed struct {
	group  string
	source Source
}

// Resolve puts entries in groups. It does not touch the folder.
func Resolve(dir string, entries []Entry, c *Config, showMissing bool) []Group {
	scope := c.Scope(dir)
	if scope == nil {
		scope = &Scope{}
	}
	rules := c.Rules

	named := map[string]placed{}
	var order []placed
	for _, g := range c.Global {
		for _, item := range g.Items {
			named[item] = placed{g.Name, FromGlobal}
		}
	}
	for _, g := range scope.Groups {
		order = append(order, placed{g.Name, FromScope})
		for _, item := range g.Items {
			named[item] = placed{g.Name, FromScope}
		}
	}
	configured := func(name string) (Source, bool) {
		for _, p := range order {
			if p.group == name {
				return p.source, true
			}
		}
		return 0, false
	}
	for _, g := range c.Global {
		if _, ok := configured(g.Name); !ok {
			order = append(order, placed{g.Name, FromGlobal})
		}
	}
	keptOut := map[string]bool{}
	for _, item := range scope.Ungrouped {
		keptOut[item] = true
	}

	// Folding first, so app-worktrees does not make app a prefix group.
	folders := map[string]bool{}
	for _, e := range entries {
		if e.Kind == Folder {
			folders[e.Name] = true
		}
	}
	folded := map[string][]Folded{}
	hidden := map[string]bool{}
	// A folder can be a note on one that is a note itself: all go to the first.
	baseOf := func(name string) string {
		for {
			_, isNamed := named[name]
			at := slices.IndexFunc(rules.FoldSuffixes, func(suffix string) bool {
				base, ok := strings.CutSuffix(name, suffix)
				return ok && folders[base]
			})
			if at < 0 || isNamed || keptOut[name] {
				return name
			}
			name = strings.TrimSuffix(name, rules.FoldSuffixes[at])
		}
	}
	for _, e := range entries {
		if e.Kind != Folder {
			continue
		}
		if base := baseOf(e.Name); base != e.Name {
			label := strings.TrimLeftFunc(e.Name[len(base):], func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
			folded[base] = append(folded[base], Folded{e.Name, label})
			hidden[e.Name] = true
		}
	}

	prefixOf := func(name string) string {
		at := -1
		for _, s := range rules.Separators {
			if i := strings.Index(name, s); i > 0 && (at < 0 || i < at) {
				at = i
			}
		}
		if at < 0 {
			return ""
		}
		return name[:at]
	}
	free := func(e Entry) bool {
		_, isNamed := named[e.Name]
		return e.Kind == Folder && utf8.ValidString(e.Name) && !hidden[e.Name] && !keptOut[e.Name] && !isNamed
	}
	prefixes := map[string]int{}
	if rules.Prefix {
		for _, e := range entries {
			if free(e) {
				prefixes[cmp.Or(prefixOf(e.Name), e.Name)]++
			}
		}
	}

	typeNames, byExtension := c.Files.table()
	var groups []Group
	at := map[string]int{}
	push := func(name string, source Source, item Item) {
		i, ok := at[name]
		if !ok {
			i = len(groups)
			at[name] = i
			groups = append(groups, Group{Name: name, Source: source})
		}
		// Files of a type can meet folders with that prefix: then it is a group.
		groups[i].Source = min(groups[i].Source, source)
		item.Source = source
		groups[i].Items = append(groups[i].Items, item)
	}

	for _, e := range entries {
		if hidden[e.Name] {
			continue
		}
		item := Item{Entry: e, Folded: folded[e.Name]}
		if p, ok := named[e.Name]; ok && !keptOut[e.Name] {
			push(p.group, p.source, item)
			continue
		}
		if rules.Prefix && free(e) {
			own := prefixOf(e.Name)
			prefix := cmp.Or(own, e.Name)
			source, isGroup := configured(prefix)
			if !isGroup {
				source = FromPrefix
			}
			// A lone shop-new still joins a group already called shop. A folder
			// without a separator needs another one to share the name with.
			least := max(rules.MinMembers, 1)
			if own == "" {
				least = max(least, 2)
			}
			if own != "" && isGroup || prefixes[prefix] >= least {
				push(prefix, source, item)
				continue
			}
		}
		if e.Kind == File && c.Files.Group {
			name := OtherFiles
			// A leading dot alone is not an extension: .gitignore has none.
			if ext := filepath.Ext(strings.TrimLeft(e.Name, ".")); len(ext) > 1 {
				if t, ok := byExtension[extension(ext)]; ok {
					name = t
				}
			}
			source, isGroup := configured(name)
			if !isGroup {
				source = FromType
			}
			push(name, source, item)
			continue
		}
		push(Ungrouped, FromNothing, item)
	}

	if showMissing {
		present := map[string]bool{}
		for _, e := range entries {
			present[e.Name] = true
		}
		for _, g := range scope.Groups {
			for _, name := range g.Items {
				if !present[name] {
					push(g.Name, FromScope, Item{Entry: Entry{name, Missing}})
				}
			}
		}
	}

	section := func(g Group) (int, int) {
		switch g.Source {
		case FromScope, FromGlobal:
			return 1, slices.IndexFunc(order, func(p placed) bool { return p.group == g.Name })
		case FromPrefix:
			return 2, 0
		case FromType:
			if i := slices.Index(typeNames, g.Name); i >= 0 {
				return 4, i
			}
			return 4, math.MaxInt
		}
		if rules.UngroupedFirst {
			return 0, 0
		}
		return 3, 0
	}
	slices.SortStableFunc(groups, func(a, b Group) int {
		sa, ia := section(a)
		sb, ib := section(b)
		return cmp.Or(cmp.Compare(sa, sb), cmp.Compare(ia, ib), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	return groups
}
