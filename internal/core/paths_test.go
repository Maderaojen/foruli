package core

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSettingsMoveOnce(t *testing.T) {
	base := t.TempDir()
	old, now := filepath.Join(base, "lsgr"), filepath.Join(base, "foruli")
	put := func(dir, text string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "groups.toml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	has := func(dir, want string) {
		t.Helper()
		if b, _ := os.ReadFile(filepath.Join(dir, "groups.toml")); string(b) != want {
			t.Errorf("%s has %q, not %q", dir, b, want)
		}
	}
	if settle(old, now) != now {
		t.Error("a new person starts in the new folder")
	}
	put(old, "mine")
	if settle(old, now) != now {
		t.Error("not moved")
	}
	has(now, "mine")
	if _, err := os.Stat(old); err == nil {
		t.Error("the old folder is still there")
	}
	put(old, "other")
	if settle(old, now) != now {
		t.Error("the new folder wins")
	}
	has(now, "mine")
	has(old, "other")
}

func TestAnEntryIsCalledWhatTheDiskCallsIt(t *testing.T) {
	same := func(names ...string) func(string) bool {
		return func(n string) bool { return slices.Contains(names, n) }
	}
	for _, c := range []struct {
		name, want string
		names      []string
		same       func(string) bool
	}{
		{"shop", "shop", []string{"Shop", "shop"}, same("shop")},
		{"Shop", "shop", []string{"a", "shop", "web"}, same("a", "shop")}, // a is a hard link
		{"caf\u00e9", "cafe\u0301", []string{"bar", "cafe\u0301"}, same("cafe\u0301")},
	} {
		if got := spelled(c.name, c.names, c.same); got != c.want {
			t.Errorf("%q is %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAnotherSpellingOfTheFolderHasItsGroups(t *testing.T) {
	p := newPlace(t, "[[scopes]]\nHERE\n[scopes.groups]\ng = ['a']\n")
	other := filepath.Join(filepath.Dir(p.dir), "W")
	if _, err := os.Stat(other); err != nil {
		t.Skip("W and w are two folders on this disk")
	}
	must(t, p.store().Add(other, "g", []string{"b"}))
	c, err := Load(p.file)
	must(t, err)
	if s := c.Scope(other); len(c.Scopes) != 1 || s == nil || len(s.Groups[0].Items) != 2 {
		t.Errorf("%+v", c.Scopes)
	}
}
