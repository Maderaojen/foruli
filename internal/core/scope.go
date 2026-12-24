package core

import (
	"reflect"
	"slices"
)

// changed is c after a change to the groups of dir. c itself stays as it is.
func (c *Config) changed(dir string, change func(lists) error) (*Config, error) {
	out := *c
	out.Scopes = slices.Clone(c.Scopes)
	s := out.Scope(dir)
	if s == nil {
		out.Scopes = append(out.Scopes, Scope{Path: Short(dir)})
		s = &out.Scopes[len(out.Scopes)-1]
	}
	s.Groups = slices.Clone(s.Groups)
	return &out, change(s)
}

// Has reports whether all of items are written under group.
func (s *Scope) Has(group string, items []string) bool {
	at := s.group(group)
	return at >= 0 && !slices.ContainsFunc(items, func(i string) bool { return !slices.Contains(s.Groups[at].Items, i) })
}

// The changes of Store, made to a scope that changed has copied. See lists.

func (s *Scope) takeOut(items []string) error {
	taken := func(n string) bool { return slices.Contains(items, n) }
	s.Ungrouped = slices.DeleteFunc(slices.Clone(s.Ungrouped), taken)
	for i, g := range s.Groups {
		s.Groups[i].Items = slices.DeleteFunc(slices.Clone(g.Items), taken)
	}
	return nil
}

func (s *Scope) put(group string, items []string) error {
	list := &s.Ungrouped
	if group != "" {
		at := s.group(group)
		if at < 0 {
			s.Groups = append(s.Groups, List{Name: group})
			at = len(s.Groups) - 1
		}
		list = &s.Groups[at].Items
	}
	*list = with(*list, items)
	return nil
}

func (s *Scope) rename(from, to string) {
	if at := s.group(from); at >= 0 {
		s.Groups[at].Name = to
	}
}

func (s *Scope) move(name, other string, after bool) error {
	from := s.group(name)
	if from < 0 || s.group(other) < 0 || name == other {
		return errShape
	}
	moved := s.Groups[from]
	s.Groups = slices.Delete(s.Groups, from, from+1)
	to := s.group(other)
	if after {
		to++
	}
	s.Groups = slices.Insert(s.Groups, to, moved)
	return nil
}

func (s *Scope) pin(items []string, on bool) error {
	s.Pinned = slices.DeleteFunc(slices.Clone(s.Pinned), func(n string) bool { return slices.Contains(items, n) })
	if on {
		s.Pinned = with(s.Pinned, items)
	} else if len(s.Pinned) == 0 {
		s.PinnedClosed = false
	}
	return nil
}

func (s *Scope) closePins(closed bool) { s.PinnedClosed = closed }

func (s *Scope) group(name string) int {
	return slices.IndexFunc(s.Groups, func(g List) bool { return g.Name == name })
}

// with is list and those of items it does not have.
func with(list, items []string) []string {
	list = slices.Clone(list)
	for _, i := range items {
		if !slices.Contains(list, i) {
			list = append(list, i)
		}
	}
	return list
}

// same reports whether two configurations say the same. An empty list is like
// none.
func (c *Config) same(other *Config) bool {
	plain := func(c *Config) Config {
		out := *c
		out.Scopes = slices.Clone(c.Scopes)
		for i := range out.Scopes {
			s := &out.Scopes[i]
			s.Pinned, s.Ungrouped = append([]string(nil), s.Pinned...), append([]string(nil), s.Ungrouped...)
			var groups []List
			for _, g := range s.Groups {
				if len(g.Items) > 0 {
					groups = append(groups, g)
				}
			}
			s.Groups = groups
		}
		return out
	}
	return reflect.DeepEqual(plain(c), plain(other))
}
