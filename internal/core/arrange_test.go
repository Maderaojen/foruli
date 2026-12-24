package core

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArrange(t *testing.T) {
	const here = "[[scopes]]\nHERE\n"
	for _, c := range []struct{ about, names, config, to, want, lists string }{
		{"a new group", "a b c", "", "a=x b=x", "a=x b=x", "x: a b"},
		{"out of one group into another", "a b", here + "[scopes.groups]\nx = ['a', 'b']\n", "a=y", "a=y b=x", "x: b | y: a"},
		{"in none", "a b", here + "[scopes.groups]\nx = ['a', 'b']\n", "a= b=x", "b=x", "x: b"},
		{"what is there already is not written", "lib-a lib-b", "", "lib-a=lib lib-b=lib", "lib-a=lib lib-b=lib", ""},
		{"a prefix group that would end is written down", "lib-a lib-b", "", "lib-a=tools lib-b=lib", "lib-a=tools lib-b=lib", "tools: lib-a | lib: lib-b"},
		{"out of a prefix group", "lib-a lib-b lib-c", "", "lib-a= lib-b=lib lib-c=lib", "lib-b=lib lib-c=lib", "ungrouped: lib-a"},
		{"not joining a new group by its prefix", "shop-a cube", "", "cube=shop shop-a=", "cube=shop", "ungrouped: shop-a | shop: cube"},
		{"out of a group and of the rule behind it", "lib-a lib-b lib-c", here + "[scopes.groups]\nx = ['lib-a']\n", "lib-a=", "lib-b=lib lib-c=lib", "ungrouped: lib-a"},
		{"out of a group for every folder", "docs", "[global.groups]\nd = ['docs']\n", "docs=", "", "ungrouped: docs"},
		{"back from ungrouped", "a", here + "ungrouped = ['a']\n", "a=x", "a=x", "x: a"},
		{"two that change places", "a b", here + "[scopes.groups]\nx = ['a']\ny = ['b']\n", "a=y b=x", "a=y b=x", "x: b | y: a"},
		{"the name for none, and one name twice", "a", "", "a=ungrouped a=x", "", ""},
	} {
		p := newPlace(t, c.config)
		for _, n := range strings.Fields(c.names) {
			must(t, os.Mkdir(filepath.Join(p.dir, n), 0o755))
		}
		var to []Placing
		for _, f := range strings.Fields(c.to) {
			name, group, _ := strings.Cut(f, "=")
			to = append(to, Placing{name, group})
		}
		writes := 0
		store := p.store()
		store.Changed = func(string, string) { writes++ }
		if err := Arrange(store, p.dir, to); err != nil {
			t.Errorf("%s: %v", c.about, err)
			continue
		}
		config, err := Load(p.file)
		must(t, err)
		entries, err := Scan(p.dir, true)
		must(t, err)
		want := map[string]string{}
		for _, f := range strings.Fields(c.want) {
			name, group, _ := strings.Cut(f, "=")
			want[name] = group
		}
		if got := Places(p.dir, entries, config); !maps.Equal(got, want) {
			t.Errorf("%s: %v, want %v", c.about, got, want)
		}
		var lists []string
		if s := config.Scope(p.dir); s != nil {
			if len(s.Ungrouped) > 0 {
				lists = append(lists, "ungrouped: "+strings.Join(s.Ungrouped, " "))
			}
			for _, g := range s.Groups {
				lists = append(lists, g.Name+": "+strings.Join(g.Items, " "))
			}
		}
		if got := strings.Join(lists, " | "); got != c.lists {
			t.Errorf("%s: the file has %q, want %q", c.about, got, c.lists)
		}
		if most := min(len(c.lists), 1); writes > 1 || c.config == "" && writes != most {
			t.Errorf("%s: %d writes", c.about, writes)
		}
	}
}

func TestArrangeWritesAllOrNothing(t *testing.T) {
	p := newPlace(t, "version = 1\n")
	must(t, os.Mkdir(filepath.Join(p.dir, "a"), 0o755))
	err, _ := Arrange(p.store(), p.dir, []Placing{{"a", "x"}, {"gone", "x"}}).(*Error)
	if err == nil || err.Code != "no-item" || p.text() != "version = 1\n" {
		t.Errorf("%v\n%s", err, p.text())
	}
}
