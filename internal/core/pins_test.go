package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPinnedHiddenEntriesShowAndMissingOnesOnlyWhenAsked(t *testing.T) {
	p := newPlace(t, "[[scopes]]\nHERE\npinned = ['gone', '.hidden', 'b', 'b']\n")
	for _, d := range []string{".hidden", "b"} {
		if err := os.MkdirAll(filepath.Join(p.dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Load(p.store().File)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := Scan(p.dir, false)
	if err != nil {
		t.Fatal(err)
	}
	names := func(missing bool) (s string) {
		pins, _, _ := Pins(p.dir, Resolve(p.dir, entries, c, missing), c, missing)
		for _, i := range pins.Items {
			s += i.Name + " "
		}
		return s
	}
	if got := names(false); got != ".hidden b " {
		t.Error(got)
	}
	if got := names(true); got != "gone .hidden b " {
		t.Error(got)
	}
}

func TestPinsAreSavedNextToTheRest(t *testing.T) {
	p := newPlace(t, "version = 1\n\n[[scopes]]\nHERE\nungrouped = ['z'] # out\n\n[scopes.groups]\ng = ['a']\n")
	before := p.text()
	must(t, p.store().Pin(p.dir, []string{"a", "z"}, true))
	must(t, p.store().ClosePins(p.dir, true))
	if s := p.scope(); len(s.Pinned) != 2 || !s.PinnedClosed || len(s.Groups) != 1 || len(s.Ungrouped) != 1 {
		t.Errorf("%+v in:\n%s", s, p.text())
	}
	must(t, p.store().Pin(p.dir, []string{"a", "z"}, false))
	if p.text() != before {
		t.Errorf("without pins the file should be as before:\n%s", p.text())
	}
}
