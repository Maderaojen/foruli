package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Maderaojen/foruli/internal/core"
)

func TestEnterGoesToTheFolder(t *testing.T) {
	m := start(t)
	at(t, m, "app")
	press(m, "down", "enter")
	if wentTo(m) != filepath.Join(m.Dir, "web") {
		t.Errorf("%q", wentTo(m))
	}
}

func TestLeavingStaysInTheFolder(t *testing.T) {
	m := start(t)
	press(m, "esc")
	if wentTo(m) != "" {
		t.Errorf("%q", wentTo(m))
	}
}

func TestSearchFindsPartsOfNamesAndGroups(t *testing.T) {
	m := start(t)
	press(m, "a", "p")
	if s := screen(m); !strings.Contains(s, "app/") || !strings.Contains(s, "api/") || strings.Contains(s, "web/") {
		t.Error(s)
	}
	press(m, "esc", "SHO")
	if s := screen(m); !strings.Contains(s, "app/") || !strings.Contains(s, "web/") || strings.Contains(s, "api/") {
		t.Error(s)
	}
	press(m, "esc", "we")
	at(t, m, "web")
	if s := screen(m); !strings.Contains(s, "shop 1") {
		t.Error(s)
	}
	press(m, "esc")
	if s := screen(m); !strings.Contains(s, "api/") {
		t.Error(s)
	}
	at(t, m, "web")
}

func TestSearchShowsWhatIsInClosedGroups(t *testing.T) {
	m := start(t)
	press(m, "up", "left")
	if s := screen(m); strings.Contains(s, "app/") || !strings.Contains(s, "▸ shop 2") {
		t.Error(s)
	}
	press(m, "app")
	at(t, m, "app")
	press(m, "esc")
	if s := screen(m); strings.Contains(s, "app/") {
		t.Error("the group should be closed again:\n" + s)
	}
}

func TestInsideAFolderAndBack(t *testing.T) {
	m := start(t)
	top := m.Dir
	press(m, "api", "right")
	if m.Dir != filepath.Join(top, "api") {
		t.Fatal(m.Dir)
	}
	at(t, m, "inner")
	press(m, "left")
	if m.Dir != top {
		t.Fatal(m.Dir)
	}
	at(t, m, "api")
}

func TestPutInAGroup(t *testing.T) {
	m := start(t)
	press(m, "api", "space", "esc", "enter", "sh", "enter")
	inGroup(t, m, "shop", "app", "web", "api")
	if !strings.Contains(screen(m), "shop") || failed(m) {
		t.Error(screen(m))
	}
}

func TestPutSeveralInANewGroup(t *testing.T) {
	m := start(t)
	press(m, "space", "space", "enter", "sites", "enter")
	inGroup(t, m, "sites", "app", "web")
	inGroup(t, m, "shop")
	if marks(m) != "" {
		t.Error("still marked")
	}
}

func TestEscCancelsPutting(t *testing.T) {
	m := start(t)
	press(m, "space", "enter", "new", "esc")
	inGroup(t, m, "shop", "app", "web")
	at(t, m, "web")
	if marks(m) != "app" {
		t.Error("the mark should stay")
	}
}

func TestTakeOutLeavesTheCursorOnTheNext(t *testing.T) {
	m := start(t)
	press(m, "space", "enter", "up", "enter")
	inGroup(t, m, "shop", "web")
	at(t, m, "web")
}

func TestAChangeThatCannotBeSavedIsSaid(t *testing.T) {
	m := start(t)
	if err := os.WriteFile(m.File, []byte("broken ["), 0o644); err != nil {
		t.Fatal(err)
	}
	press(m, "space", "enter", "up", "enter")
	if !failed(m) {
		t.Error(screen(m))
	}
	if b, _ := os.ReadFile(m.File); string(b) != "broken [" {
		t.Errorf("the file was changed: %q", b)
	}
}

func TestPreviewFollowsTheCursor(t *testing.T) {
	m := start(t)
	press(m, "notes")
	settle(m)
	if s := screen(m); !strings.Contains(s, "hello notes") {
		t.Error(s)
	}
	press(m, "tab")
	settle(m)
	if s := screen(m); !strings.Contains(s, "hello notes") || !strings.Contains(s, "────") {
		t.Error(s)
	}
	press(m, "tab")
	if s := screen(m); strings.Contains(s, "hello notes") {
		t.Error(s)
	}
}

func TestEveryScreenFitsItsWindow(t *testing.T) {
	long := strings.Repeat("很長的名字", 12)
	for _, w := range []int{20, 40, 60, 76, 100, 200} {
		for _, h := range []int{6, 12, 18, 40} {
			m := start(t)
			if err := os.Mkdir(filepath.Join(m.Dir, long), 0o755); err != nil {
				t.Fatal(err)
			}
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			for _, keys := range [][]string{{"ctrl+r"}, {"tab"}, {"tab"}, {"tab"}, {"a"}, {long}, {"esc"}, {"space", "enter"}, {"很長的組"}, {"down"}, {"esc"}, {"up", "up", "up"}, {"ctrl+a"}, {"esc", "?"}, {"down"}, {"esc"}, {"esc", "esc", "home", "enter"}, {"esc"}} {
				press(m, keys...)
				lines := strings.Split(m.View(), "\n")
				if len(lines) != h {
					t.Errorf("%dx%d after %v: %d lines", w, h, keys, len(lines))
				}
				for _, l := range lines {
					if ansi.StringWidth(l) > w {
						t.Errorf("%dx%d after %v: too wide: %q", w, h, keys, ansi.Strip(l))
					}
				}
			}
			press(m, "esc", "app")
			m.SetupFile = "~/.config/fish/conf.d/lsgr.fish"
			press(m, "enter")
			lines := strings.Split(m.View(), "\n")
			if len(lines) != h || !strings.Contains(screen(m), "Not now") {
				t.Errorf("%dx%d, the question:\n%s", w, h, screen(m))
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > w {
					t.Errorf("%dx%d, the question is too wide: %q", w, h, ansi.Strip(l))
				}
			}
			press(m, "esc", "esc", "esc", "esc")
			if s := screen(m); w >= 40 && !strings.Contains(s, "Esc leave") {
				t.Errorf("%dx%d does not say how to leave:\n%s", w, h, s)
			}
		}
	}
}

func TestNamesCannotDriveTheTerminal(t *testing.T) {
	m := start(t)
	if err := os.Mkdir(filepath.Join(m.Dir, "a\x1b]0;x\x07b"), 0o755); err != nil {
		t.Skip("this system has no such names")
	}
	press(m, "ctrl+r")
	if strings.Contains(m.View(), "\x1b]0") {
		t.Error("the name reached the terminal as it is")
	}
}

func TestEnterOffersTheSetup(t *testing.T) {
	calls := 0
	offered := func(result error) *model {
		m := start(t)
		m.SetupFile, m.Setup = "~/.bashrc", func() error { calls++; return result }
		press(m, "enter")
		if s := screen(m); wentTo(m) != "" || calls != 0 || !strings.Contains(s, "~/.bashrc") {
			t.Fatalf("it should ask first:\n%s", s)
		}
		return m
	}
	m := offered(nil)
	press(m, "esc")
	if wentTo(m) != "" || calls != 0 {
		t.Error("Esc should change nothing")
	}
	m = offered(nil)
	press(m, "n")
	if wentTo(m) != filepath.Join(m.Dir, "app") || calls != 0 {
		t.Error("no should go without setting up")
	}
	m = offered(nil)
	press(m, "right", "enter")
	if wentTo(m) != filepath.Join(m.Dir, "app") || calls != 0 {
		t.Error("the second button is no")
	}
	m = offered(nil)
	press(m, "enter")
	if wentTo(m) != filepath.Join(m.Dir, "app") || calls != 1 {
		t.Error("yes should set up and go")
	}
	calls = 0
	m = offered(core.Fail("setup-write", "file", "x", "reason", "read-only"))
	press(m, "enter")
	if wentTo(m) != "" || !strings.Contains(screen(m), "read-only") {
		t.Errorf("a failure should be said:\n%s", screen(m))
	}
}

func TestAFoldersPreviewHasTheGroupsOneSeesInside(t *testing.T) {
	m := start(t)
	api := filepath.Join(m.Dir, "api")
	for _, d := range []string{"pay-in", "pay-out", "zoo"} {
		if err := os.Mkdir(filepath.Join(api, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(api, "README.md"), []byte("# Paying\n\nWhat it does.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (core.Store{File: m.File}).Add(api, "animals", []string{"zoo"}); err != nil {
		t.Fatal(err)
	}
	c, err := core.Load(m.File)
	if err != nil {
		t.Fatal(err)
	}
	m.Config = c
	lines, err := m.inside(t.Context(), api, 60, 20)
	if err != nil {
		t.Fatal(err)
	}
	got := ansi.Strip(strings.Join(append(lines[1:2:2], lines[3:]...), "\n"))
	want := "What it does.\n\nanimals 1\n  zoo/\npay 2\n  pay-in/   pay-out/\nungrouped 1\n  inner/\ndocuments 1\n  README.md"
	if got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestALowPreviewUsesAllItsLines(t *testing.T) {
	m := start(t)
	lines, err := m.inside(t.Context(), m.Dir, 60, 8) // 3 groups of one line, room for 5 lines
	if err != nil {
		t.Fatal(err)
	}
	if got := ansi.Strip(strings.Join(lines[3:], "\n")); got != "shop 2\n  app/   web/\nungrouped 1\n  api/\ndocuments 1" {
		t.Errorf("got:\n%s", got)
	}
}

func TestAFoldersPreviewFitsAndCountsWhatIsLeftOut(t *testing.T) {
	m := start(t)
	api := filepath.Join(m.Dir, "api")
	for i := range 300 {
		if err := os.WriteFile(filepath.Join(api, strings.Repeat("字", i%30)+strconv.Itoa(i)+".png"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []int{8, 20, 60, 200} {
		for h := 1; h < 40; h += 3 {
			lines, err := m.inside(t.Context(), api, w, h)
			if err != nil || len(lines) > h {
				t.Errorf("%dx%d: %d lines, %v", w, h, len(lines), err)
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > w {
					t.Errorf("%dx%d is too wide: %q", w, h, ansi.Strip(l))
				}
			}
			s := ansi.Strip(strings.Join(lines, "\n"))
			if w >= 20 && h >= 10 && (!strings.Contains(s, "inner/") || !strings.Contains(s, "images 300") || !strings.Contains(s, " more")) {
				t.Errorf("%dx%d:\n%s", w, h, s)
			}
		}
	}
}

func TestEscGoesBackOneStepAtATime(t *testing.T) {
	m := start(t)
	press(m, "app", "space")
	if cmd := press(m, "esc"); searched(m) != "" || marks(m) != "app" || !strings.Contains(screen(m), "Esc unmark") {
		t.Errorf("%v, first the search:\n%s", cmd != nil, screen(m))
	}
	press(m, "esc")
	if marks(m) != "" || !strings.Contains(screen(m), "Esc leave") {
		t.Error("then the marks:\n" + screen(m))
	}
}

func TestMarksStayFromOneSearchToTheNext(t *testing.T) {
	m := start(t)
	press(m, "api", "space", "esc", "web", "space", "enter", "both", "enter")
	inGroup(t, m, "both", "web", "api")
}

func TestTheFirstAndLastLineKeepTheirPlace(t *testing.T) {
	m := start(t)
	for _, keys := range [][]string{{}, {"we"}, {"space"}, {"enter"}, {"x"}, {"enter"}, {"esc"}} {
		press(m, keys...)
		lines := strings.Split(screen(m), "\n")
		if !strings.Contains(lines[0], "›") || !strings.Contains(lines[len(lines)-1], "Esc ") {
			t.Errorf("after %v:\n%s", keys, screen(m))
		}
	}
}

// Input methods compose at the terminal's cursor, so it has to be at the text.
func TestTheCursorIsWhereTextGoes(t *testing.T) {
	m := start(t)
	check := func(after string) {
		t.Helper()
		lines := strings.Split(screen(m), "\n")
		var y, x int
		at, _ := m.caret.Load().(string)
		if _, err := fmt.Sscanf(at, "\x1b[%d;%dH", &y, &x); err != nil {
			t.Fatalf("%q: %v", at, err)
		}
		if before := ansi.Truncate(lines[y-1], x-1, ""); !strings.HasSuffix(before, after) {
			t.Errorf("%d,%d is after %q, not %q", x, y, before, after)
		}
	}
	check("› ")
	press(m, "測試")
	check("› 測試")
	press(m, "esc", "space", "enter")
	check("│  › ")
	press(m, "新組")
	check("│  › 新組")
	m.Update(tea.WindowSizeMsg{Width: 50, Height: 12})
	check("│  › 新組")
}

func TestAPinIsAlsoInItsGroup(t *testing.T) {
	m := start(t)
	press(m, "down", "shift+up")
	s := screen(m)
	if strings.Count(s, "web/") != 2 || !strings.Contains(s, "▾ pinned 1") || !strings.Contains(s, "3 groups · 4 entries") {
		t.Error(s)
	}
	if name, group := cursor(m); name != "web" || group != "shop" {
		t.Errorf("the cursor went to %s in %q", name, group)
	}
	inGroup(t, m, "shop", "app", "web")
	press(m, "we")
	if s := screen(m); strings.Count(s, "web/") != 1 {
		t.Error("a search should find it once:\n" + s)
	}
	press(m, "esc", "shift+down")
	if s := screen(m); strings.Contains(s, "pinned 1") || pinsOf(t, m) != "" {
		t.Error(s)
	}
}

func TestPinsKeepTheirOrderAndUngroupedOnesCanBePinned(t *testing.T) {
	m := start(t)
	press(m, "web", "shift+up", "esc", "api", "shift+up", "esc", "app", "space", "esc", "web", "space", "shift+up")
	if got := pinsOf(t, m); got != "web api app" {
		t.Error(got)
	}
	press(m, "esc", "home", "down", "down", "shift+down") // api, in the pins
	if name, group := cursor(m); name != "app" || group != core.Pinned || pinsOf(t, m) != "web app" {
		t.Errorf("%s in %q:\n%s", name, group, screen(m))
	}
	press(m, "space", "enter", "up", "enter") // out of its group, still pinned
	inGroup(t, m, "shop", "web")
	if got := pinsOf(t, m); got != "web app" {
		t.Error(got)
	}
}

func TestClosedPinsStayClosed(t *testing.T) {
	m := start(t)
	press(m, "shift+up", "home", "left")
	for _, n := range []*model{m, again(t, m)} {
		if s := screen(n); !strings.Contains(s, "▸ pinned 1") || strings.Count(s, "app/") != 1 {
			t.Error(s)
		}
	}
	press(m, "home", "right")
	if s := screen(again(t, m)); !strings.Contains(s, "▾ pinned 1") {
		t.Error(s)
	}
}

func TestBackFromAFolderToWhereItWasEntered(t *testing.T) {
	m := start(t)
	press(m, "shift+up", "right", "left")
	if name, group := cursor(m); name != "app" || group != "shop" {
		t.Errorf("%s in %q", name, group)
	}
	press(m, "home", "down", "right", "left")
	if name, group := cursor(m); name != "app" || group != core.Pinned {
		t.Errorf("%s in %q", name, group)
	}
}

func TestShiftUpPinsAndShiftDownUnpins(t *testing.T) {
	m := start(t)
	press(m, "shift+up", "shift+up")
	if got := pinsOf(t, m); got != "app" {
		t.Error(got)
	}
	press(m, "shift+down", "shift+down")
	if got := pinsOf(t, m); got != "" {
		t.Error(got)
	}
}

func TestTheCursorStepsOverTheLineBelowThePins(t *testing.T) {
	m := start(t)
	press(m, "shift+up", "home")
	where := func() string {
		name, group := cursor(m)
		return m.label(core.Group{Name: group, Source: map[bool]core.Source{true: core.FromPin}[group == core.Pinned]}) + ":" + name
	}
	var got []string
	for range 4 {
		got = append(got, where())
		press(m, "down")
	}
	press(m, "up", "up", "up")
	got = append(got, where())
	if want := []string{"pinned:", "pinned:app", "shop:", "shop:app", "pinned:app"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestSpaceMarksAndEnterPutsInAGroup(t *testing.T) {
	m := start(t)
	press(m, "ap", "space", "space")
	if searched(m) != "ap" || marks(m) != "api app" || !strings.Contains(screen(m), "Enter move to group") {
		t.Fatalf("%q, %v:\n%s", searched(m), marks(m), screen(m))
	}
	press(m, "enter", "new", "space", "one", "enter")
	inGroup(t, m, "new one", "app", "api")
	if wentTo(m) != "" {
		t.Error("Enter should not leave while entries are marked")
	}
}

func TestABarFindsAnyOfSeveral(t *testing.T) {
	m := start(t)
	for query, want := range map[string]string{
		"web|api":  "web api",
		"web｜NOTE": "web notes.md",
		"web|":     "web", // still typing the second
		"|":        "app web api notes.md",
		"shop|api": "app web api",
		"none|web": "web",
	} {
		press(m, query)
		got := listed(m)
		press(m, "esc")
		if got != want {
			t.Errorf("%s finds %v, not %s", query, got, want)
		}
	}
}

func TestAllThatASearchFindsCanBeMarkedAndMoved(t *testing.T) {
	m := start(t)
	press(m, "web|api", "ctrl+a", "esc")
	if s := screen(m); marks(m) != "api web" || !strings.Contains(s, "app/") || !strings.Contains(s, "2 marked") {
		t.Fatalf("%v:\n%s", marks(m), s)
	}
	press(m, "enter", "both", "enter")
	inGroup(t, m, "both", "web", "api")
	press(m, "ctrl+a", "ctrl+a")
	if marks(m) != "" {
		t.Error("a second time should take the marks away")
	}
}

func TestSpaceOnAHeadingMarksWhatTheSearchLeavesOfTheGroup(t *testing.T) {
	m := start(t)
	press(m, "home", "space")
	if marks(m) != "app web" {
		t.Error(marks(m))
	}
	press(m, "space", "ap", "home", "space")
	if marks(m) != "app" {
		t.Error(marks(m))
	}
}

func TestTakingOutLeavesAloneWhatIsInNoGroup(t *testing.T) {
	m := start(t)
	press(m, "app|api", "ctrl+a", "enter", "up", "enter")
	inGroup(t, m, "shop", "web")
	if failed(m) {
		t.Error(screen(m))
	}
	press(m, "esc", "api", "space", "enter")
	if s := screen(m); strings.Contains(s, "Remove from group") {
		t.Error("api is in no group already:\n" + s)
	}
}

func TestADotFindsHiddenEntriesAndMarksKeepThem(t *testing.T) {
	m := start(t)
	if err := os.Mkdir(filepath.Join(m.Dir, ".secret"), 0o755); err != nil {
		t.Fatal(err)
	}
	press(m, "ctrl+r")
	if s := screen(m); strings.Contains(s, ".secret") {
		t.Error(s)
	}
	press(m, ".")
	if s := screen(m); !strings.Contains(s, ".secret") || strings.Contains(s, "notes.md") {
		t.Error(s)
	}
	press(m, "space", "esc")
	if s := screen(m); !strings.Contains(s, "● .secret") {
		t.Error("a marked entry should stay in sight:\n" + s)
	}
	press(m, "enter", "shop", "enter")
	inGroup(t, m, "shop", "app", "web", ".secret")
	if s := screen(m); strings.Contains(s, "missing") || strings.Contains(s, ".secret/") {
		t.Error("hidden again, and not missing:\n" + s)
	}
}

func TestUndoTakesBackOneChangeAfterAnother(t *testing.T) {
	m := start(t)
	first := fileText(t, m)
	press(m, "ctrl+a", "enter", "all", "enter")
	inGroup(t, m, "all", "app", "web", "api", "notes.md")
	press(m, "home", "down", "shift+up", "home", "left") // a pin, and the pins closed
	press(m, "ctrl+z")
	if pinsOf(t, m) != "" || !strings.Contains(screen(m), "Undone") {
		t.Error(screen(m))
	}
	inGroup(t, m, "all", "app", "web", "api", "notes.md")
	press(m, "ctrl+z")
	if got := fileText(t, m); got != first {
		t.Errorf("got:\n%s", got)
	}
	if s := screen(m); !strings.Contains(s, "shop 2") {
		t.Error(s)
	}
	press(m, "ctrl+z")
	if !failed(m) {
		t.Error("there is nothing left to undo")
	}
}

func TestUndoLeavesAFileThatChangedElsewhere(t *testing.T) {
	m := start(t)
	press(m, "shift+up")
	if err := (core.Store{File: m.File}).Add(m.Dir, "other", []string{"api"}); err != nil {
		t.Fatal(err)
	}
	press(m, "ctrl+z")
	inGroup(t, m, "other", "api")
	if !failed(m) || pinsOf(t, m) != "app" {
		t.Error(screen(m))
	}
}

func TestUndoNeverTakesBackAChangeMadeElsewhere(t *testing.T) {
	m := start(t)
	press(m, "shift+up")
	elsewhere(t, m, "other", "api")
	press(m, "home", "left", "ctrl+z") // closing the pins is no step of its own
	inGroup(t, m, "other", "api")
	if s := screen(m); strings.Contains(s, "Undone") {
		t.Error(s)
	}
	press(m, "api", "space", "enter", "mine", "enter", "ctrl+z") // what came after it can be
	inGroup(t, m, "other", "api")
	if s := screen(m); !strings.Contains(s, "Undone") {
		t.Error(s)
	}
}

func TestAFailedUndoLeavesTheHistoryOfTheOtherSession(t *testing.T) {
	m := start(t)
	press(m, "shift+up")
	other := again(t, m)
	press(other, "web", "shift+up")
	press(m, "ctrl+z")
	if s := screen(m); strings.Contains(s, "Undone") || pinsOf(t, m) != "app web" {
		t.Error(s)
	}
	press(again(t, m), "ctrl+z")
	if got := pinsOf(t, m); got != "app" {
		t.Errorf("the other change could not be undone: %q", got)
	}
}

func TestReadingAgainDropsMarksOfWhatIsGoneAndSeesOtherGroups(t *testing.T) {
	m := start(t)
	press(m, "api", "space", "esc")
	if err := os.RemoveAll(filepath.Join(m.Dir, "api")); err != nil {
		t.Fatal(err)
	}
	elsewhere(t, m, "other", "notes.md")
	press(m, "ctrl+r")
	if s := screen(m); strings.Contains(s, "marked") || strings.Contains(s, "Esc unmark") || !strings.Contains(s, "other 1") {
		t.Error(s)
	}
}

func TestRenameAndDissolveAGroup(t *testing.T) {
	m := start(t)
	press(m, "home", "enter", "ctrl+u", "stores", "enter")
	inGroup(t, m, "stores", "app", "web")
	inGroup(t, m, "shop")
	if _, group := cursor(m); group != "stores" {
		t.Error(group)
	}
	press(m, "enter", "ctrl+u", "ungrouped", "enter")
	if !failed(m) {
		t.Error("that name is taken")
	}
	press(m, "enter", "down", "enter")
	inGroup(t, m, "stores")
	press(m, "ctrl+z")
	inGroup(t, m, "stores", "app", "web")
}

func TestAGroupMadeByARuleCanBeRenamedAndDissolved(t *testing.T) {
	m := start(t)
	for _, d := range []string{"pay-in", "pay-out"} {
		if err := os.Mkdir(filepath.Join(m.Dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	press(m, "ctrl+r")
	toGroup(m, "pay")
	press(m, "enter", "ment", "enter")
	inGroup(t, m, "payment", "pay-in", "pay-out")
	press(m, "ctrl+z")
	toGroup(m, "pay")
	press(m, "enter", "down", "enter")
	if s := screen(m); strings.Contains(s, "pay 2") || !strings.Contains(s, "ungrouped 3") {
		t.Error(s)
	}
}

func TestShiftArrowsOnAGroupChangeTheOrder(t *testing.T) {
	m := start(t)
	press(m, "api", "space", "esc", "enter", "alpha", "enter", "notes", "space", "esc", "enter", "beta", "enter")
	order := func() string {
		c, err := core.Load(m.File)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, g := range c.Scope(m.Dir).Groups {
			names = append(names, g.Name)
		}
		return strings.Join(names, " ")
	}
	toGroup(m, "beta")
	press(m, "shift+up", "shift+up", "shift+up")
	if got := order(); got != "beta shop alpha" {
		t.Error(got)
	}
	press(m, "shift+down")
	if got := order(); got != "shop beta alpha" {
		t.Error(got)
	}
	if _, group := cursor(m); group != "beta" {
		t.Error(group)
	}
}

func TestNothingMovesWhileTyping(t *testing.T) {
	m := start(t)
	edge := func() int { return column(strings.Split(m.View(), "\n")[0], "entries") }
	before := edge()
	press(m, "a")
	if after := edge(); after != before {
		t.Errorf("the summary went from %d to %d", before, after)
	}

	dialogs := map[string][]string{
		"placing": {"space", "enter"}, "managing": {"home", "enter"},
		"asking": {"*"}, "commanding": {"*", "down", "enter", "up", "enter"},
	}
	for name, keys := range dialogs {
		m := withAI(t, sites)
		press(m, keys...)
		for range 80 {
			press(m, "w")
			borders := map[int]bool{}
			for _, l := range strings.Split(m.View(), "\n") {
				if plain := ansi.Strip(l); strings.Contains(plain, "│  ") && strings.Count(plain, "│") >= 2 {
					borders[column(l[:strings.LastIndex(l, "│")+len("│")], "│")] = true
				} else if strings.Contains(plain, "╮") {
					borders[column(l, "╮")] = true
				}
			}
			if len(borders) != 1 {
				t.Fatalf("%s: the border is at %v:\n%s", name, borders, screen(m))
			}
		}
	}
}

func TestOneOfSomethingIsNotSeveral(t *testing.T) {
	m := start(t)
	press(m, "web")
	if s := screen(m); !strings.Contains(s, "1 group · 1 entry") {
		t.Error(s)
	}
	for _, key := range []string{"ui-groups", "ui-items", "ai-changes"} {
		if m.count(key, 1) == "" || !strings.Contains(m.count(key, 2), "2") {
			t.Errorf("no text for %s", key)
		}
	}
}

func TestNotNowIsRemembered(t *testing.T) {
	m := start(t)
	m.SetupFile, m.Setup = "~/.bashrc", func() error { t.Error("set up"); return nil }
	press(m, "enter", "esc")
	press(m, "enter")
	if s := screen(m); !strings.Contains(s, "Not now") {
		t.Fatalf("Esc is no answer:\n%s", s)
	}
	press(m, "n")
	next := again(t, m)
	next.SetupFile = "~/.bashrc"
	press(next, "enter")
	if wentTo(next) != filepath.Join(m.Dir, "app") {
		t.Errorf("asked again:\n%s", screen(next))
	}
}

func TestMovingToTheSameGroupIsNoMove(t *testing.T) {
	m := start(t)
	before := fileText(t, m)
	press(m, "space", "enter", "shop", "enter")
	if s := screen(m); !strings.Contains(s, "app was already in shop") || fileText(t, m) != before {
		t.Error(s)
	}
	press(m, "app|api", "ctrl+a", "enter", "shop", "enter")
	inGroup(t, m, "shop", "app", "web", "api")
	if s := screen(m); !strings.Contains(s, "Added api to shop") {
		t.Error(s)
	}
}

func TestDrawingDoesNotReadTheDisk(t *testing.T) {
	m := start(t)
	if err := os.MkdirAll(filepath.Join(m.Dir, "app-worktrees", "one"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.File, []byte(fileText(t, m)+"\n[rules]\nfold_suffixes = [\"-worktrees\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = again(t, m)
	press(m, "shift+up")
	before := screen(m)
	if !strings.Contains(before, "+1 worktrees") {
		t.Fatal(before)
	}
	if err := os.RemoveAll(m.Dir); err != nil {
		t.Fatal(err)
	}
	if after := screen(m); after != before {
		t.Error(after)
	}
}

func TestSeveralCharactersAtOnceAreText(t *testing.T) {
	m := start(t)
	at := func(want string) {
		t.Helper()
		if s := strings.Split(screen(m), "\n")[0]; !strings.Contains(s, "› "+want) {
			t.Errorf("not %q: %s", want, s)
		}
	}
	for _, word := range []string{"left", "home", "enter", "ctrl+z", "backspace"} {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(word)})
		at(word)
		press(m, "esc")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("*"), Paste: true})
	at("*")
	press(m, "esc", "space", "enter")
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("esc")})
	press(m, "enter")
	inGroup(t, m, "esc", "app")
}

func TestQuestionMarkShowsEveryKey(t *testing.T) {
	m := start(t)
	press(m, "?")
	s := screen(m)
	for _, key := range []string{"Ctrl+Z", "Ctrl+A", "Shift+↑ ↓", "hidden entries"} {
		if !strings.Contains(s, key) {
			t.Errorf("no %s in:\n%s", key, s)
		}
	}
	press(m, "esc", "a")
	if searched(m) != "a" {
		t.Error(searched(m))
	}
}

func TestUndoGoesBackTwentyChangesTheNextTime(t *testing.T) {
	m := start(t)
	texts := []string{fileText(t, m)}
	for i := range 25 {
		press(m, "api", "space", "esc", "enter", "group "+strconv.Itoa(i), "enter")
		texts = append(texts, fileText(t, m))
	}
	next := again(t, m)
	for i := range 20 {
		press(next, "ctrl+z")
		if got := fileText(t, next); got != texts[24-i] {
			t.Fatalf("undo %d gave:\n%s", i+1, got)
		}
	}
	press(next, "ctrl+z")
	if s := screen(next); fileText(t, next) != texts[5] || !strings.Contains(s, "Nothing to undo") {
		t.Error(s)
	}

	press(next, "shift+up")
	elsewhere(t, next, "other", "notes.md")
	now := fileText(t, next)
	last := again(t, next)
	press(last, "ctrl+z")
	if s := screen(last); fileText(t, last) != now || strings.Contains(s, "Undone") {
		t.Error(s)
	}
}
