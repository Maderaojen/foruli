package core

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
)

type place struct {
	t         *testing.T
	dir, file string
}

func newPlace(t *testing.T, text string) place {
	root := t.TempDir()
	p := place{t, filepath.Join(Real(root), "w"), filepath.Join(root, "c", "groups.toml")}
	must(t, os.Mkdir(p.dir, 0o755))
	if text != "" {
		must(t, os.Mkdir(filepath.Dir(p.file), 0o755))
		must(t, os.WriteFile(p.file, []byte(strings.ReplaceAll(text, "HERE", "path = '"+p.dir+"'")), 0o600))
	}
	return p
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (p place) store() Store { return Store{File: p.file} }

func (p place) text() string {
	text, err := os.ReadFile(p.file)
	must(p.t, err)
	return string(text)
}

func (p place) scope() Scope {
	p.t.Helper()
	c, err := Load(p.file)
	if err != nil {
		p.t.Fatalf("%v in:\n%s", err, p.text())
	}
	return *c.Scope(p.dir)
}

func TestTheFirstChangeMakesTheFile(t *testing.T) {
	p := newPlace(t, "")
	must(t, p.store().Add(p.dir, "遊 戲\"", []string{"a", `b"\`}))
	if got := p.scope().Groups; !reflect.DeepEqual(got, []List{{"遊 戲\"", []string{"a", `b"\`}}}) {
		t.Error(got)
	}
	if !strings.HasPrefix(p.text(), "version = 1\n") {
		t.Error(p.text())
	}
}

func TestCommentsStay(t *testing.T) {
	p := newPlace(t, "# mine\nversion = 1\n\n[[scopes]] # work\nHERE\n\n[scopes.groups]\n# fun\ngames = [\n  \"a\", # first\n  \"b\",\n]\n\n# later\n[rules]\nmin_members = 3 # three\n")
	must(t, p.store().Add(p.dir, "games", []string{"c"}))
	must(t, p.store().Add(p.dir, "new", []string{"d"}))
	want := "# mine\nversion = 1\n\n[[scopes]] # work\nHERE\n\n[scopes.groups]\n# fun\ngames = [\n  \"a\",  # first\n  \"b\",\n  \"c\",\n]\nnew = [\"d\"]\n\n# later\n[rules]\nmin_members = 3 # three\n"
	if got := strings.ReplaceAll(p.text(), "path = '"+p.dir+"'", "HERE"); got != want {
		t.Errorf("got:\n%s", got)
	}
	if got := p.scope().Groups; !reflect.DeepEqual(got, []List{{"games", []string{"a", "b", "c"}}, {"new", []string{"d"}}}) {
		t.Error(got)
	}
}

func TestBracketsInStringsAndCommentsDoNotEndAList(t *testing.T) {
	p := newPlace(t, "[[scopes]]\nHERE\n[scopes.groups]\n\"a#[\" = [ # ]\n  'x]', \"y\\\"]\", # ]\n]\nb = ['z']\n")
	must(t, p.store().Add(p.dir, "a#[", []string{"new"}))
	must(t, p.store().Remove(p.dir, []string{"x]"}, []string{"x]"}))
	s := p.scope()
	if !reflect.DeepEqual(s.Groups, []List{{"a#[", []string{`y"]`, "new"}}, {"b", []string{"z"}}}) || !reflect.DeepEqual(s.Ungrouped, []string{"x]"}) {
		t.Errorf("%+v in:\n%s", s, p.text())
	}
}

func TestOnlyThisFoldersGroupsChange(t *testing.T) {
	p := newPlace(t, "[[scopes]]\npath = '~/one'\n[scopes.groups]\ng = ['a']\n[[scopes]]\nHERE\n[[scopes]]\npath = '~/two'\n[scopes.groups]\ng = ['a']\n")
	must(t, p.store().Add(p.dir, "g", []string{"b"}))
	c, err := Load(p.file)
	must(t, err)
	for i, want := range []string{"a", "b", "a"} {
		if got := c.Scopes[i].Groups[0].Items; !reflect.DeepEqual(got, []string{want}) {
			t.Errorf("scope %d: %v", i, got)
		}
	}
}

func TestAddingMovesAndAnEmptyGroupGoes(t *testing.T) {
	p := newPlace(t, "[[scopes]]\nHERE\nungrouped = ['b']\n[scopes.groups]\nold = ['a']\n")
	must(t, p.store().Add(p.dir, "new", []string{"a", "b"}))
	if s := p.scope(); !reflect.DeepEqual(s.Groups, []List{{"new", []string{"a", "b"}}}) || len(s.Ungrouped) != 0 {
		t.Errorf("%+v", s)
	}
}

func TestRemovingCanKeepOut(t *testing.T) {
	p := newPlace(t, "[[scopes]]\nHERE\ngroups.g = ['a', 'b', 'c']\n")
	must(t, p.store().Remove(p.dir, []string{"a", "b"}, []string{"b"}))
	if s := p.scope(); !reflect.DeepEqual(s.Groups[0].Items, []string{"c"}) || !reflect.DeepEqual(s.Ungrouped, []string{"b"}) {
		t.Errorf("%+v", s)
	}
}

func TestWhatCannotBeChangedSafelyIsNotTouched(t *testing.T) {
	for text, want := range map[string]string{
		"version = 9\n": "config-version",
		"not toml [":    "config-syntax",
		"scopes = [{path = '/x', groups = {g = ['a']}}]\n": "config-shape",
	} {
		if runtime.GOOS == "windows" {
			text = strings.ReplaceAll(text, "/x", "C:/x")
		}
		p := newPlace(t, text)
		err, _ := p.store().Add(p.dir, "g", []string{"a"}).(*Error)
		if err == nil || err.Code != want {
			t.Errorf("%q gives %v, want %s", text, err, want)
		}
		if p.text() != text {
			t.Errorf("changed to:\n%s", p.text())
		}
	}
}

func TestWritersAtTheSameTimeLoseNothing(t *testing.T) {
	p := newPlace(t, "")
	var wait sync.WaitGroup
	for n := range 12 {
		wait.Go(func() {
			if err := p.store().Add(p.dir, "g", []string{fmt.Sprint("item", n)}); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if got := p.scope().Groups[0].Items; len(got) != 12 {
		t.Error(got)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(p.file), ".foruli-*"))
	if len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestALinkedFileStaysALinkAndKeepsItsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege there")
	}
	p := newPlace(t, "version = 1\n")
	real := filepath.Join(t.TempDir(), "dotfiles.toml")
	must(t, os.Rename(p.file, real))
	must(t, os.Symlink(real, p.file))
	must(t, p.store().Add(p.dir, "g", []string{"a"}))
	link, err := os.Lstat(p.file)
	must(t, err)
	info, err := os.Stat(real)
	must(t, err)
	if link.Mode()&os.ModeSymlink == 0 || info.Mode().Perm() != 0o600 || len(p.scope().Groups) != 1 {
		t.Errorf("link %v, file %v", link.Mode(), info.Mode())
	}
}

func TestMovingAGroupTakesItsCommentAlong(t *testing.T) {
	p := newPlace(t, "[[scopes]]\nHERE\n\n[scopes.groups]\na = ['1']\n# about b\nb = [\n  '2', # two\n]\nc = ['3']\n\n# rules\n[rules]\nmin_members = 3\n")
	must(t, p.store().MoveGroup(p.dir, "b", "a", false))
	must(t, p.store().MoveGroup(p.dir, "a", "c", true))
	want := "[scopes.groups]\n# about b\nb = [\n  '2', # two\n]\nc = ['3']\na = ['1']\n\n# rules\n"
	if !strings.Contains(p.text(), want) {
		t.Errorf("got:\n%s", p.text())
	}
}

// every is one of each kind of change.
func every(p place) map[string]func() error {
	s := p.store()
	return map[string]func() error{
		"add":    func() error { return s.Add(p.dir, "web", []string{"one"}) },
		"new":    func() error { return s.Add(p.dir, "fresh", []string{"a", "one"}) },
		"remove": func() error { return s.Remove(p.dir, []string{"a", "b"}, []string{"b"}) },
		"pin":    func() error { return s.Pin(p.dir, []string{"one"}, true) },
		"unpin":  func() error { return s.Pin(p.dir, []string{"p"}, false) },
		"close":  func() error { return s.ClosePins(p.dir, true) },
		"open":   func() error { return s.ClosePins(p.dir, false) },
		"rename": func() error { return s.RenameGroup(p.dir, "web", "net", []string{"a", "by-rule"}) },
		"move":   func() error { return s.MoveGroup(p.dir, "web", "y", true) },
	}
}

func TestNothingIsLostToTextThatIsHardToEdit(t *testing.T) {
	const two = "[[scopes]]\npath = '~/two'\npinned = ['keep']\n[scopes.groups]\ng = ['keep']\n"
	for about, text := range map[string]string{
		"a multi-line string in a list":        "[[scopes]]\nHERE\npinned = ['p']\n[scopes.groups]\nweb = ['''\na''']\ny = ['c.txt']\n" + two,
		"a multi-line string before the scope": "[rules]\nungrouped_label = \"\"\"\nx\n\ny\"\"\"\n[[scopes]]\nHERE\npinned = ['p']\n[scopes.groups]\nweb = ['a']\ny = ['b']\n" + two,
		"scopes in capitals":                   "[[Scopes]]\npath = '~/one'\n[Scopes.groups]\ng = ['keep']\n",
		"a list in capitals":                   "[[scopes]]\nHERE\nPinned = []\n[scopes.groups]\nweb = ['a']\ny = ['b']\n",
	} {
		for name := range every(place{}) {
			p := newPlace(t, text)
			before := p.text()
			err, _ := every(p)[name]().(*Error)
			if err == nil || err.Code != "config-shape" || p.text() != before {
				t.Errorf("%s, %s: %v, and the file is\n%s", about, name, err, p.text())
			}
		}
	}
}

func TestEveryChangeKeepsTheRestOfTheFile(t *testing.T) {
	const before = "# top\nversion = 1\n[[scopes]]\npath = '~/one' # one\npinned = ['x']\n[scopes.groups]\ng = ['x']\n\n[[scopes]]\nHERE\npinned = ['p'] # pins\npinned_closed = true\n[scopes.groups]\nweb = ['a'] # web\ny = ['b']\n\n[[scopes]]\npath = '~/two'\n[scopes.groups]\ng = ['x']\n# end\n"
	for about, as := range map[string]func(string) string{
		"plain": func(s string) string { return s },
		"BOM":   func(s string) string { return "\ufeff" + s },
		"CRLF":  func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") },
	} {
		for name := range every(place{}) {
			p := newPlace(t, as(before))
			if err := every(p)[name](); err != nil {
				t.Errorf("%s, %s: %v", about, name, err)
				continue
			}
			p.scope() // can be read
			got := p.text()
			start, _, _ := strings.Cut(as(before), "HERE") // as far as this scope
			_, end, _ := strings.Cut(as(before), "y = ['b']")
			if !strings.HasPrefix(got, start) || !strings.HasSuffix(got, end[strings.Index(end, "[["):]) {
				t.Errorf("%s, %s:\n%s", about, name, got)
			}
			if about == "CRLF" && strings.Count(got, "\n") != strings.Count(got, "\r\n") {
				t.Errorf("%s: line ends are mixed: %q", name, got)
			}
		}
	}
}

func TestAnEditThatChangesMoreIsRefused(t *testing.T) {
	p := newPlace(t, "[[scopes]]\nHERE\n[scopes.groups]\nweb = ['a']\ny = ['b']\n")
	before := p.text()
	err, _ := p.store().edit(p.dir, func(l lists) error {
		if t, ok := l.(*scopeText); ok {
			t.lines = t.lines[:len(t.lines)-1] // a mistake of the editor
		}
		return l.put("web", []string{"c"})
	}).(*Error)
	if err == nil || err.Code != "config-shape" || p.text() != before {
		t.Errorf("%v\n%s", err, p.text())
	}
}

func TestAFolderWhoseNameIsNotTextIsRefused(t *testing.T) {
	p := newPlace(t, "")
	err, _ := p.store().Add(p.dir+"\xff", "g", []string{"a"}).(*Error)
	if _, stat := os.Stat(p.file); err == nil || err.Code != "item-name" || stat == nil {
		t.Errorf("%v", err)
	}
}

func TestALinkToAFileThatIsNotThereYetStays(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege there")
	}
	p := newPlace(t, "version = 1\n")
	must(t, os.Remove(p.file))
	must(t, os.Symlink("../dotfiles.toml", p.file))
	must(t, p.store().Add(p.dir, "g", []string{"a"}))
	real := filepath.Join(filepath.Dir(p.file), "..", "dotfiles.toml")
	if to, err := os.Readlink(p.file); err != nil || to != "../dotfiles.toml" || len(p.scope().Groups) != 1 {
		t.Errorf("%q %v", to, err)
	}
	if _, err := os.Stat(real); err != nil {
		t.Error(err)
	}
}
