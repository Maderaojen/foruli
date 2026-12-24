package main

// Runs the built program on temporary folders.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var program string

// LSGR_PROGRAM tests a program built elsewhere, on a computer without Go.
func TestMain(m *testing.M) {
	if program = os.Getenv("LSGR_PROGRAM"); program != "" {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "lsgr")
	if err != nil {
		panic(err)
	}
	program = filepath.Join(dir, "lsgr.exe")
	if out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type place struct {
	t                  *testing.T
	work, config, file string
}

func newPlace(t *testing.T, names string) place {
	t.Helper()
	root := t.TempDir()
	p := place{t, filepath.Join(root, "work"), filepath.Join(root, "config"), filepath.Join(root, "config", "foruli", "groups.toml")}
	p.must(os.Mkdir(p.work, 0o755))
	for _, name := range strings.Fields(names) {
		if folder, ok := strings.CutSuffix(name, "/"); ok {
			p.must(os.MkdirAll(filepath.Join(p.work, folder), 0o755))
		} else {
			p.must(os.WriteFile(filepath.Join(p.work, name), nil, 0o644))
		}
	}
	return p
}

func (p place) must(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

func (p place) writeConfig(text string) {
	p.must(os.MkdirAll(filepath.Dir(p.file), 0o755))
	p.must(os.WriteFile(p.file, []byte(text), 0o644))
}

func (p place) read() string {
	text, err := os.ReadFile(p.file)
	p.must(err)
	return string(text)
}

func (p place) hasConfig() bool {
	_, err := os.Stat(p.file)
	return err == nil
}

func (p place) runIn(dir string, args ...string) (string, string, error) {
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+p.config, "APPDATA="+p.config, "LSGR_LANG=en")
	var out, errs strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	return out.String(), errs.String(), err
}

func (p place) ok(args ...string) string {
	p.t.Helper()
	out, errs, err := p.runIn(p.work, args...)
	if err != nil {
		p.t.Fatalf("%v: %v %s", args, err, errs)
	}
	return out
}

func (p place) fails(want string, args ...string) {
	p.t.Helper()
	_, errs, err := p.runIn(p.work, args...)
	if err == nil || !strings.Contains(errs, want) {
		p.t.Errorf("%v: %v, %q does not say %q", args, err, errs, want)
	}
}

func (p place) gives(want string, args ...string) {
	p.t.Helper()
	if got := p.ok(args...); got != want {
		p.t.Errorf("%v:\n got %q\nwant %q", args, got, want)
	}
}

// lists is gives without the first line, the path.
func (p place) lists(want string, args ...string) {
	p.t.Helper()
	if _, got, _ := strings.Cut(p.ok(args...), "\n"); got != want {
		p.t.Errorf("%v:\n got %q\nwant %q", args, got, want)
	}
}

func TestWorksWithoutAnyConfiguration(t *testing.T) {
	p := newPlace(t, "app-api/ app-web/ solo/ README.md photo.jpg")
	p.lists("\napp\n  app-api/\n  app-web/\n\nungrouped\n  solo/\n\nimages\n  photo.jpg\n\ndocuments\n  README.md\n")
	if p.hasConfig() {
		t.Error("listing must not write anything")
	}
}

func TestAnEmptyFolderIsFine(t *testing.T) { newPlace(t, "").lists("\n(empty)\n") }

func TestPipedOutputHasNoColour(t *testing.T) {
	if out := newPlace(t, "a/ b.txt").ok(); strings.Contains(out, "\x1b") {
		t.Errorf("%q", out)
	}
}

func TestGroupsFilterAndFoldersOnly(t *testing.T) {
	p := newPlace(t, "a-1/ a-2/ b/ x.png y.png")
	p.gives("a          2\nungrouped  1\nimages     2\n", "-g")
	p.gives("a-1\na-2\n", "-f", "a")
	p.gives("x.png\ny.png\n", "-f", "圖片")
	p.gives("a          2\nungrouped  1\n", "-dg")
	p.fails("a, ungrouped, images", "-f", "nope")
	p.fails("cannot be used together", "-g", "-f", "a")
	p.fails("no option --nope", "--nope")
	p.fails("no option -x", "-gx")
	p.fails("-f needs a value", "-f")
	p.fails("no folder or command called sugest. See lsgr --help", "sugest")
	p.fails("Cannot read", "./sugest")
	p.fails("lsgr suggest --ai needs a terminal", "suggest", "--ai")
	p.fails("one folder", "a-1", "a-2")
}

func TestNamesGoToOtherProgramsAsTheyAre(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("such names cannot be made there")
	}
	p := newPlace(t, "")
	var want string
	for _, n := range []string{"-\x90abc.txt", "\x1b[31mred.txt", "b.txt"} {
		p.must(os.WriteFile(filepath.Join(p.work, n), nil, 0o644))
	}
	for _, n := range []string{"\x1b[31mred.txt", "-\x90abc.txt", "b.txt"} {
		want += n + "\n"
	}
	p.gives(want, "-f", "documents")
}

func TestJSONIsVersioned(t *testing.T) {
	var v struct {
		Version int
		Groups  []struct {
			Source string
			Items  []json.RawMessage
		}
	}
	p := newPlace(t, "a/ b.png")
	p.must(json.Unmarshal([]byte(p.ok("--json")), &v))
	var item map[string]any
	p.must(json.Unmarshal(v.Groups[0].Items[0], &item))
	if v.Version != 1 || item["name"] != "a" || item["kind"] != "folder" || len(item["folded"].([]any)) != 0 || v.Groups[1].Source != "files" {
		t.Errorf("%+v %v", v, item)
	}
}

func TestHiddenEntriesNeedAll(t *testing.T) {
	p := newPlace(t, ".git/ a/")
	p.gives("a\n", "-f", "ungrouped")
	p.gives(".git\na\n", "-a", "-f", "ungrouped")
}

func TestAddMovesAndRmStaysOut(t *testing.T) {
	p := newPlace(t, "app-api/ app-web/ app-cli/ solo/")
	p.ok("add", "tools", "app-cli/", "./solo")
	p.gives("app-cli\nsolo\n", "-f", "tools")
	p.ok("add", "fun", "solo")
	p.gives("tools  1\nfun    1\napp    2\n", "-g")
	if out := p.ok("add", "fun", "solo"); out != "In fun already: solo\n" {
		t.Errorf("%q", out)
	}
	p.ok("rm", "app-cli", "solo")
	// Without a record the prefix rule would take app-cli back.
	p.gives("app        2\nungrouped  2\n", "-g")
	p.fails("not in a group", "rm", "solo")
}

func TestAFileTakenOutReturnsToItsType(t *testing.T) {
	p := newPlace(t, "a.png")
	p.ok("add", "trip", "a.png")
	p.gives("trip  1\n", "-g")
	p.ok("rm", "a.png")
	p.gives("images  1\n", "-g")
}

func TestGroupsBelongToOneFolder(t *testing.T) {
	p := newPlace(t, "api/ sub/api/")
	p.ok("add", "backend", "api")
	if out, _, _ := p.runIn(filepath.Join(p.work, "sub"), "-g"); out != "ungrouped  1\n" {
		t.Errorf("%q", out)
	}
}

func TestAddRefusesWhatItCannotMean(t *testing.T) {
	p := newPlace(t, "a/ sub/b/")
	p.fails("not in this folder", "add", "g", "typo")
	p.fails("not directly", "add", "g", "sub/b")
	p.fails("not directly", "add", "g", "..")
	p.fails("lsgr rm a", "add", "未分組", "a")
	p.fails("needs a name", "add", " ", "a")
	p.fails("Usage: lsgr add GROUP ITEM...", "add", "g")
	if p.hasConfig() {
		t.Error("nothing should be saved")
	}
}

func TestMissingEntriesShowOnRequestAndCanBeRemoved(t *testing.T) {
	p := newPlace(t, "a/ b/")
	p.ok("add", "g", "a", "b")
	p.must(os.Remove(filepath.Join(p.work, "b")))
	p.lists("\ng\n  a/\n")
	p.lists("\ng\n  a/\n  b (missing)\n", "--show-missing")
	p.ok("rm", "b")
	p.lists("\ng\n  a/\n", "--show-missing")
}

func TestWhatIsLeftOutIsNotMissing(t *testing.T) {
	p := newPlace(t, "a/ notes.md .hid/")
	p.ok("add", "g", "a", "notes.md", ".hid")
	p.lists("\ng\n  a/\n", "-d", "--show-missing")
	p.lists("\ng\n  a/\n  notes.md\n", "--show-missing")
	p.lists("\ng\n  .hid/\n  a/\n  notes.md\n", "-a", "--show-missing")
}

func TestFoldedFoldersAreCounted(t *testing.T) {
	p := newPlace(t, "app/ app-worktrees/one/ app-worktrees/two/")
	p.writeConfig("[rules]\nfold_suffixes = ['-worktrees']\n")
	p.lists("\nungrouped\n  app/ +2 worktrees\n")
}

func TestAMistakeInTheFileIsExplainedAndHelpStillWorks(t *testing.T) {
	p := newPlace(t, "a/")
	p.writeConfig("[rules\n")
	p.fails("groups.toml has a mistake")
	if out := p.ok("--help"); !strings.Contains(out, "lsgr <COMMAND>") {
		t.Error(out)
	}
}

func TestAFolderNamedLikeACommandCanBeListed(t *testing.T) {
	newPlace(t, "add/inside/").lists("\nungrouped\n  inside/\n", "./add")
}

func TestSuggestOnlyShowsWhenNobodyCanAnswer(t *testing.T) {
	p := newPlace(t, "three-lab/ merge-lab/ x/")
	if out := p.ok("suggest"); !strings.Contains(out, "lab") || !strings.Contains(out, "Nothing was saved") || p.hasConfig() {
		t.Error(out)
	}
}

func TestSuggestLeavesAloneWhatWasTakenOut(t *testing.T) {
	p := newPlace(t, "x-lab/ y-lab/ z-lab/ x-app/ y-app/")
	p.ok("add", "g", "x-lab")
	p.ok("rm", "x-lab")
	// By the prefix rule x and y are groups; without it only words are left.
	p.writeConfig(p.read() + "[rules]\nprefix = false\n")
	if out := p.ok("suggest"); !strings.Contains(out, "z-lab") || strings.Contains(out, "x-lab") {
		t.Error(out)
	}
}

func TestBrokenLinksAndClosedFoldersDoNotStopTheListing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege there")
	}
	p := newPlace(t, "a/ closed/")
	p.must(os.Symlink("nowhere", filepath.Join(p.work, "dead")))
	closed := filepath.Join(p.work, "closed")
	p.must(os.Chmod(closed, 0))
	defer os.Chmod(closed, 0o755)
	p.lists("\nungrouped\n  a/\n  closed/\n  dead (broken link)\n")
}
