package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// show is `group: a b | group: c`, in display order.
func show(t *testing.T, names, config string) string {
	t.Helper()
	dir := Real(filepath.Join(t.TempDir(), "w")) // not on disk
	var entries []Entry
	for _, n := range strings.Fields(names) {
		if folder, ok := strings.CutSuffix(n, "/"); ok {
			entries = append(entries, Entry{folder, Folder})
		} else {
			entries = append(entries, Entry{n, File})
		}
	}
	var groups []string
	for _, g := range Resolve(dir, entries, parse(t, strings.ReplaceAll(config, "HERE", "path = '"+dir+"'")), true) {
		var items []string
		for _, i := range g.Items {
			s := i.Name
			for _, f := range i.Folded {
				s += "+" + f.Label
			}
			if i.Kind == Missing {
				s += "?"
			}
			items = append(items, s)
		}
		groups = append(groups, g.Name+": "+strings.Join(items, " "))
	}
	return strings.Join(groups, " | ")
}

func TestResolve(t *testing.T) {
	const here = "[[scopes]]\nHERE\n"
	for _, c := range []struct{ about, names, config, want string }{
		{"prefixes group folders only", "app/ app-web/ one-off/ app-notes.md", "",
			"app: app app-web | ungrouped: one-off | documents: app-notes.md"},
		{"a lone folder is not a group", "cube/", "[rules]\nmin_members = 1", "ungrouped: cube"},
		{"a lone prefix can be", "cube-x/", "[rules]\nmin_members = 1", "cube: cube-x"},
		{"prefix can be off", "a-1/ a-2/", "[rules]\nprefix = false", "ungrouped: a-1 a-2"},
		{"the first matching layer wins", "api/ wiki/ x-1/ x-2/ x-3/",
			"[global.groups]\ndocs = ['api', 'wiki', 'x-1']\n" + here + "ungrouped = ['x-1']\n[scopes.groups]\nbackend = ['api']",
			"backend: api | docs: wiki | x: x-2 x-3 | ungrouped: x-1"},
		{"a prefix joins the group of that name", "billing/ shop-new/", here + "[scopes.groups]\nshop = ['billing']", "shop: billing shop-new"},
		{"folding needs the base folder", "app/ app-worktrees/ lib-worktrees/", "[rules]\nfold_suffixes = ['-worktrees']",
			"ungrouped: app+worktrees lib-worktrees"},
		{"a folder placed by name is not folded", "app/ app-worktrees/",
			"[rules]\nfold_suffixes = ['-worktrees']\n" + here + "[scopes.groups]\ng = ['app-worktrees']", "g: app-worktrees | ungrouped: app"},
		{"folds of folds stay in sight", "app/ app-worktrees/ app-worktrees-worktrees/", "[rules]\nfold_suffixes = ['-worktrees']",
			"ungrouped: app+worktrees+worktrees-worktrees"},
		{"a folder placed by name everywhere is not folded", "app/ app-worktrees/", "[rules]\nfold_suffixes = ['-worktrees']\n[global.groups]\ng = ['app-worktrees']",
			"g: app-worktrees | ungrouped: app"},
		{"files go to their type after folders", ".gitignore LICENSE a.PNG b.jpg c.json d.xyz z/", "",
			"ungrouped: z | images: a.PNG b.jpg | data: c.json | other-files: .gitignore LICENSE d.xyz"},
		{"a file placed by name leaves its type", "a.png b.png", here + "[scopes.groups]\ntrip = ['a.png']", "trip: a.png | images: b.png"},
		{"a file kept out goes to its type", "a.png", "[global.groups]\ntrip = ['a.png']\n" + here + "ungrouped = ['a.png']", "images: a.png"},
		{"file types can be added", "a.png b.psd", "[files.types]\ndesign = ['psd']", "images: a.png | design: b.psd"},
		{"file types can be off", "a.png", "[files]\ngroup = false", "ungrouped: a.png"},
		{"only the scope reports missing entries", "here/", "[global.groups]\ng = ['gone']\n" + here + "[scopes.groups]\ns = ['lost', 'here']", "s: here lost?"},
		{"ungrouped can be first", "a-1/ a-2/ z/", "[rules]\nungrouped_position = 'first'", "ungrouped: z | a: a-1 a-2"},
		{"names that are not ASCII", "照片-一/ 照片-二/ -x/", "", "照片: 照片-一 照片-二 | ungrouped: -x"},
	} {
		if got := show(t, c.names, c.config); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.about, got, c.want)
		}
	}
}

// Folders called code-… and files of the type code are under one heading, but
// only the folders are in a group.
func TestAPrefixCanBeTheNameOfAFileType(t *testing.T) {
	p := newPlace(t, "")
	for _, n := range []string{"code-a", "code-b"} {
		must(t, os.Mkdir(filepath.Join(p.dir, n), 0o755))
	}
	must(t, os.WriteFile(filepath.Join(p.dir, "a.go"), nil, 0o644))
	entries, err := Scan(p.dir, true)
	must(t, err)
	if g := Resolve(p.dir, entries, Default(), false); len(g) != 1 || g[0].Source != FromPrefix || len(g[0].Items) != 3 {
		t.Errorf("%+v", g)
	}
	if err, _ := TakeOut(p.store(), Default(), p.dir, []string{"a.go"}).(*Error); err == nil || err.Code != "not-grouped" {
		t.Error(err)
	}
	must(t, TakeOut(p.store(), Default(), p.dir, []string{"a.go", "code-a"}))
	if got := p.scope().Ungrouped; !slices.Equal(got, []string{"code-a"}) {
		t.Error(got)
	}
}
