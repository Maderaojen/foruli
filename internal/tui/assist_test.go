package tui

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/Maderaojen/foruli/internal/ai"
	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

// This test program is also the AI tool that the tests ask.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "view" { // see TestTheToolEndsWithTheView
		runView(os.Args[2])
		return
	}
	if says := os.Getenv("FAKE_AI"); says != "" {
		if file := os.Getenv("FAKE_AI_HEARS"); file != "" {
			request, _ := io.ReadAll(os.Stdin)
			_ = os.WriteFile(file, request, 0o600)
		}
		if file := os.Getenv("FAKE_AI_STARTED"); file != "" {
			_ = os.WriteFile(file+".part", []byte(strconv.Itoa(os.Getpid())), 0o600)
			_ = os.Rename(file+".part", file)
		}
		if says == "hang" {
			time.Sleep(time.Minute)
		}
		os.Stdout.WriteString(says)
		return
	}
	os.Setenv("PATH", "")                       // no test may find an AI tool of this computer
	lipgloss.SetColorProfile(termenv.TrueColor) // colours must not change widths
	os.Exit(m.Run())
}

// withAI starts with a folder where api and docs have no group, and a tool that
// has been chosen but not allowed.
func withAI(t *testing.T, says string) *model {
	t.Helper()
	m := start(t)
	t.Cleanup(m.discard)
	if err := os.Mkdir(filepath.Join(m.Dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	press(m, "ctrl+r")
	answers(t, m, says)
	return m
}

func answers(t *testing.T, m *model, says string) {
	t.Helper()
	t.Setenv("FAKE_AI", says)
	s, err := ai.LoadSettings(ai.SettingsFile(m.groupsFile()))
	if err != nil {
		t.Fatal(err)
	}
	tool, _ := ai.Own(`"` + os.Args[0] + `"`)
	s.Choose(tool)
	if err := s.Save(ai.SettingsFile(m.groupsFile())); err != nil {
		t.Fatal(err)
	}
}

// wait runs what a key started until the answer is there.
func wait(t *testing.T, m *model, cmd tea.Cmd) {
	t.Helper()
	if dialog(m) != "waiting" {
		t.Fatalf("nothing is asked:\n%s", screen(m))
	}
	m.Update(answerOf(t, running(cmd)))
}

// running runs a command and those it consists of.
func running(cmd tea.Cmd) chan tea.Msg {
	msgs := make(chan tea.Msg, 16)
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		go func() {
			msg := c()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, c := range batch {
					run(c)
				}
				return
			}
			msgs <- msg
		}()
	}
	run(cmd)
	return msgs
}

func answerOf(t *testing.T, msgs chan tea.Msg) answerMsg {
	t.Helper()
	for late := time.After(20 * time.Second); ; {
		select {
		case msg := <-msgs:
			if a, ok := msg.(answerMsg); ok {
				return a
			}
		case <-late:
			t.Fatal("no answer")
		}
	}
}

const sites = `{"groups":[{"name":"Sites","items":[1,2]}]}`

// proposed is a draft that puts api and docs in Sites.
func proposed(t *testing.T) *model {
	m := withAI(t, sites)
	press(m, "*", "enter")
	wait(t, m, press(m, "enter"))
	if !previewing(m) {
		t.Fatal(screen(m))
	}
	return m
}

func saved(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAFolderIsAllowedOnce(t *testing.T) {
	m := withAI(t, sites)
	press(m, "*")
	if s := screen(m); !strings.Contains(s, "2 entries") {
		t.Error(s)
	}
	press(m, "enter")
	if s := screen(m); dialog(m) != "allowing" || !strings.Contains(s, "Allow") {
		t.Fatal(s)
	}
	press(m, "right", "enter")
	if dialog(m) != "asking" {
		t.Fatal("no means back")
	}
	wait(t, m, press(m, "enter", "enter"))
	press(m, "*", "down", "enter") // discard
	if previewing(m) {
		t.Fatal(screen(m))
	}
	wait(t, m, press(m, "*", "enter"))

	press(m, "*", "down", "enter", "*", "down", "down", "enter", "*", "enter")
	if dialog(m) != "allowing" {
		t.Error("withdrawn, so ask again:\n" + screen(m))
	}
}

func TestADraftIsSavedOnlyWhenApplied(t *testing.T) {
	m := proposed(t)
	real := realFile(m)
	before := saved(t, real)
	if s := screen(m); !strings.Contains(s, "Sites 2") || !strings.Contains(s, "+ api") || !strings.Contains(s, "2 changes") || strings.Contains(s, "+ app") {
		t.Error(s)
	}
	press(m, "space", "enter", "shop", "enter") // adjust it: api goes to shop
	if saved(t, real) != before {
		t.Fatal("written before it was applied")
	}
	press(m, "esc", "enter")
	if previewing(m) || m.File != real {
		t.Fatal(screen(m))
	}
	inGroup(t, m, "Sites", "docs")
	inGroup(t, m, "shop", "app", "web", "api")
	press(m, "esc")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	if saved(t, real) != before {
		t.Error("one undo takes all of it back")
	}
}

func TestDiscardingChangesNothing(t *testing.T) {
	m := proposed(t)
	real, folder := realFile(m), draftFolder(m)
	before := saved(t, real)
	press(m, "*", "down", "enter")
	if previewing(m) || saved(t, real) != before || m.File != real {
		t.Error(screen(m))
	}
	if _, err := os.Stat(folder); err == nil {
		t.Error("the draft is still there")
	}
}

func TestContinuingWithTheTool(t *testing.T) {
	m := proposed(t)
	answers(t, m, `{"groups":[{"name":"Docs","items":[2]}]}`)
	wait(t, m, press(m, "*", "docs alone", "enter"))
	inGroup(t, m, "Docs", "docs")
	inGroup(t, m, "Sites")
	press(m, "*")
	if s := screen(m); strings.Contains(s, "docs alone") {
		t.Error("what was sent should not still be there:\n" + s)
	}
	press(m, "esc")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	inGroup(t, m, "Sites", "api", "docs")
}

func TestADraftIsDecidedOnBeforeGoingOn(t *testing.T) {
	m := proposed(t)
	dir := m.Dir
	press(m, "enter")
	press(m, "right")
	press(m, "left")
	if m.Dir != dir || wentTo(m) != "" || !previewing(m) {
		t.Error(screen(m))
	}
	press(m, "esc")
	if dialog(m) != "asking" {
		t.Error("Esc asks what to do with it:\n" + screen(m))
	}
}

func TestOnlyWhatIsMarkedIsGrouped(t *testing.T) {
	m := withAI(t, `{"groups":[{"name":"Sites","items":[1,2,3]}]}`)
	at(t, m, "app")
	press(m, "space", "*", "enter")
	wait(t, m, press(m, "enter"))
	inGroup(t, m, "Sites", "app")
	inGroup(t, m, "shop", "web")
}

func TestABadAnswerChangesNothing(t *testing.T) {
	m := withAI(t, "Sorry, no.")
	before := saved(t, m.File)
	press(m, "*", "by theme", "enter")
	wait(t, m, press(m, "enter"))
	if previewing(m) || !failed(m) || saved(t, m.File) != before {
		t.Error(screen(m))
	}
	press(m, "*")
	if !strings.Contains(screen(m), "by theme") {
		t.Error("what was typed should still be there:\n" + screen(m))
	}
}

func TestCancellingWhileWaiting(t *testing.T) {
	m := withAI(t, "hang")
	press(m, "*", "enter")
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("FAKE_AI_STARTED", started)
	msgs := running(press(m, "enter"))
	eventually(t, "the tool did not start", func() bool { _, err := os.Stat(started); return err == nil })
	press(m, "esc")
	if dialog(m) != "asking" || previewing(m) {
		t.Error(screen(m))
	}
	m.Update(answerOf(t, msgs))
	if dialog(m) != "asking" || previewing(m) {
		t.Error("a cancelled answer was used")
	}
}

func TestGroupsChangedElsewhereAreKept(t *testing.T) {
	m := proposed(t)
	if err := (core.Store{File: realFile(m)}).Add(m.Dir, "other", []string{"docs"}); err != nil {
		t.Fatal(err)
	}
	before := saved(t, realFile(m))
	press(m, "*", "enter")
	if !previewing(m) || !failed(m) || saved(t, realFile(m)) != before {
		t.Error(screen(m))
	}
}

func TestUndoTheNextTime(t *testing.T) {
	m := start(t)
	before := saved(t, m.File)
	press(m, "down", "down", "space", "enter", "sites", "enter")
	c, err := core.Load(m.File)
	if err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(m.Dir, "api")
	next, err := newModel(Options{Dir: inside, File: m.File, Config: c, Text: text.New("en")})
	if err != nil {
		t.Fatal(err)
	}
	next.Update(tea.KeyMsg{Type: tea.KeyCtrlZ})
	if saved(t, m.File) != before || next.Dir != m.Dir {
		t.Errorf("%s in %s", saved(t, m.File), next.Dir)
	}
}

func TestEveryDialogFitsLowAndNarrowWindows(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 30}, {Width: 40, Height: 12}} {
		m := withAI(t, sites)
		m.Text = text.Of("zh-TW")
		m.Update(size)
		check := func(name string) {
			if lines := strings.Split(screen(m), "\n"); len(lines) != size.Height {
				t.Errorf("%s in %v has %d lines", name, size, len(lines))
			}
		}
		press(m, "*")
		check("asking")
		press(m, "enter")
		check("allowing")
		press(m, "esc", "down", "enter")
		check("choosing")
		press(m, "up", "enter")
		check("commanding")
	}
}

func TestAnAccountThatIsGoneIsAskedAbout(t *testing.T) {
	m := start(t)
	file := ai.SettingsFile(m.File)
	if err := (&ai.Settings{Version: 1, Tool: "janus:claude:none such"}).Save(file); err != nil {
		t.Fatal(err)
	}
	press(m, "*")
	if s := screen(m); dialog(m) != "choosing" || !strings.Contains(s, "cannot be used now") {
		t.Error(s)
	}
}

// heard is what the tool is told when the marked entries, or else those without
// a group, are grouped.
func heard(t *testing.T, m *model, marked ...string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "request")
	t.Setenv("FAKE_AI_HEARS", file)
	for _, name := range marked {
		press(m, name, "space", "esc")
	}
	press(m, "*", "enter")
	wait(t, m, press(m, "enter"))
	return saved(t, file)
}

func TestWhatIsLeftOutIsNotSent(t *testing.T) {
	folder := func() *model {
		m := withAI(t, `{"groups":[]}`)
		for _, d := range []string{".hidden", "taken", "passwords"} {
			if err := os.Mkdir(filepath.Join(m.Dir, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(m.Dir, "passwords", "bank"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := (core.Store{File: m.File}).Remove(m.Dir, []string{"taken"}, []string{"taken"}); err != nil {
			t.Fatal(err)
		}
		return again(t, m)
	}
	has := func(sent, name string) bool { return strings.Contains(sent, `"`+name+`"`) }

	sent := heard(t, folder())
	if !has(sent, "docs") || !has(sent, "passwords") || has(sent, "taken") || has(sent, ".hidden") || has(sent, "bank") {
		t.Error(sent)
	}
	sent = heard(t, folder(), ".hidden", "docs", "taken")
	if !has(sent, "docs") || !has(sent, "taken") || has(sent, ".hidden") || has(sent, "api") {
		t.Error(sent)
	}
}

// shortPaths makes the test's folders as short as a person's: ~/001.
func shortPaths(t *testing.T, m *model) {
	t.Helper()
	t.Setenv("HOME", filepath.Dir(m.Dir))
	t.Setenv("USERPROFILE", filepath.Dir(m.Dir))
}

// permission is the dialog that asks for it, for a tool that may open files or not.
func permission(t *testing.T, textOnly bool, w, h int) *model {
	t.Helper()
	m := withAI(t, sites)
	shortPaths(t, m)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	press(m, "*")
	m.assist.tool.TextOnly = textOnly
	press(m, "enter")
	return m
}

func TestAllOfThePermissionQuestionCanBeReached(t *testing.T) {
	for _, size := range [][2]int{{40, 12}, {100, 16}, {100, 18}, {30, 8}} {
		m := permission(t, false, size[0], size[1])
		if s := screen(m); !strings.Contains(s, "▸ Cancel") || !strings.Contains(s, "Let ") || size[0] >= 40 && !strings.Contains(s, "↑↓ scroll") {
			t.Errorf("%v: it should start at the question, with no chosen:\n%s", size, s)
		}
		seen := ""
		for range 60 {
			s := screen(m)
			if !strings.Contains(s, "Allow") || !strings.Contains(s, "Cancel") {
				t.Fatalf("%v: no buttons:\n%s", size, s)
			}
			seen += s
			press(m, "down")
		}
		folder := filepath.Base(m.Dir)
		for _, want := range []string{"Let ", folder, "name", "README", "Not sent", "prevent", "ai.toml"} {
			if !strings.Contains(seen, want) {
				t.Errorf("%v: %q cannot be reached", size, want)
			}
		}
		press(m, "enter")
		if s, err := ai.LoadSettings(ai.SettingsFile(m.File)); err != nil || len(s.Allowed) != 0 {
			t.Errorf("%v: allowed without being asked: %v", size, err)
		}
	}
}

func TestThePermissionQuestionFitsAnOrdinaryTerminal(t *testing.T) {
	for _, language := range text.Languages {
		m := withAI(t, sites)
		m.Text = text.Of(language)
		shortPaths(t, m)
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		press(m, "*", "enter")
		if s := screen(m); strings.Contains(s, "↑↓") || !strings.Contains(s, "ai.toml") {
			t.Error(s)
		}
		// Made smaller while it is open, it is not all in sight any more.
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 12})
		if s := screen(m); !strings.Contains(s, "▸ "+m.Text.Get("ai-allow-no")) {
			t.Error(s)
		}
	}
}

func TestAToolThatMayOpenFilesIsWarnedAbout(t *testing.T) {
	const warning = "open other files"
	if s := screen(permission(t, false, 100, 30)); !strings.Contains(s, warning) {
		t.Error(s)
	}
	if s := screen(permission(t, true, 100, 30)); strings.Contains(s, warning) {
		t.Error(s)
	}
}

// runView is the whole view on this terminal, for the folder dir.
func runView(dir string) {
	file := filepath.Join(filepath.Dir(dir), "groups.toml")
	c, err := core.Load(file)
	if err == nil {
		_, err = Run(Options{Dir: dir, File: file, Config: c, Text: text.Of("en"), Assist: true})
	}
	if err != nil {
		os.Stderr.WriteString(err.Error())
		os.Exit(1)
	}
}

func TestAnOwnCommandIsCheckedWhenItIsEntered(t *testing.T) {
	m := withAI(t, sites)
	press(m, "*", "down", "enter", "up", "enter", "ctrl+u", "nonexist --quiet", "enter")
	if s := screen(m); !strings.Contains(s, "Your own command") || !strings.Contains(s, "no command nonexist") {
		t.Fatalf("it should say so and stay:\n%s", s)
	}
	press(m, "enter")
	if s, err := ai.LoadSettings(ai.SettingsFile(m.File)); err != nil || strings.Contains(s.Command, "nonexist") || len(s.Allowed) != 0 {
		t.Error(s, err)
	}
	press(m, "ctrl+u", `"`+os.Args[0]+`" --quiet`, "enter")
	if s := screen(m); strings.Contains(s, "nonexist") || !strings.Contains(s, "Group them") {
		t.Fatal(s)
	}
	press(m, "enter")
	wait(t, m, press(m, "enter"))
	if s := screen(m); !strings.Contains(s, "Sites 2") {
		t.Error(s)
	}
}

func TestWhyThereIsNothingToGroup(t *testing.T) {
	m := start(t)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	press(m, "api", "right", "right") // into the empty folder inner
	press(m, "*")
	if s := screen(m); !strings.Contains(s, "nothing to group here") {
		t.Error(s)
	}
	m = start(t)
	press(m, "api", "space", "esc", "enter", "shop", "enter", "*")
	if s := screen(m); !strings.Contains(s, "Every entry has a group") {
		t.Error(s)
	}
}

func TestWhatWasTakenOutIsCounted(t *testing.T) {
	m := withAI(t, sites)
	press(m, "app", "space", "enter", "up", "enter", "esc")
	if err := (core.Store{File: m.File}).Remove(m.Dir, []string{"app"}, []string{"app"}); err != nil {
		t.Fatal(err)
	}
	press(m, "ctrl+r", "*")
	if s := screen(m); !strings.Contains(s, "2 entries, without 1 you took out") {
		t.Error(s)
	}
}

// Every key that the last line names in a preview does what is said there, and
// nothing is saved.
func TestThePreviewsKeysDoWhatTheLastLineSays(t *testing.T) {
	typedAs := map[string]string{
		"Enter": "enter", "Space": "space", "Esc": "esc", "Tab": "tab", "Ctrl+A": "ctrl+a",
		"Shift+↑": "shift+up", "Shift+↓": "shift+down", "Shift+↑↓": "shift+up", "←→": "left",
	}
	does := map[string]func(before string, m *model) bool{
		"apply / adjust": func(_ string, m *model) bool { return dialog(m) == "asking" },
		"end preview":    func(_ string, m *model) bool { return dialog(m) == "asking" },
		"move to group":  func(_ string, m *model) bool { return dialog(m) == "placing" },
		"edit group":     func(_ string, m *model) bool { return dialog(m) == "managing" },
		"keys":           func(_ string, m *model) bool { return dialog(m) == "helping" },
		"mark":           func(_ string, m *model) bool { return marks(m) != "" },
		"mark the group": func(_ string, m *model) bool { return marks(m) == "api docs" },
		"mark all":       func(_ string, m *model) bool { return strings.Contains(marks(m), "api") },
		"unmark":         func(_ string, m *model) bool { return marks(m) == "" },
		"clear search":   func(_ string, m *model) bool { return searched(m) == "" },
		"pin":            func(_ string, m *model) bool { return pinsOf(t, m) != "" },
		"unpin":          func(_ string, m *model) bool { return pinsOf(t, m) == "" },
		"open / close":   func(_ string, m *model) bool { return strings.Contains(screen(m), "▸ Sites 2") },
		"preview":        func(before string, m *model) bool { return screen(m) != before },
		"reorder": func(_ string, m *model) bool {
			s := screen(m)
			return strings.Index(s, "▾ Sites") < strings.Index(s, "▾ shop")
		},
	}
	for name, keys := range map[string][]string{
		"an entry": {}, "a heading": {"up"}, "a mark": {"api", "space", "esc"}, "a search": {"api"},
		"a mark and a search": {"api", "space"}, "a pin": {"shift+up"},
	} {
		at := func() *model {
			m := proposed(t)
			m.Update(tea.WindowSizeMsg{Width: 300, Height: 24})
			press(m, keys...)
			return m
		}
		lines := strings.Split(screen(at()), "\n")
		hints := strings.Split(strings.TrimSpace(lines[len(lines)-1]), "  ·  ")
		if len(hints) < 5 || !strings.HasPrefix(hints[0], "* ") {
			t.Errorf("%s: %q", name, hints)
		}
		for _, hint := range hints {
			key, what, _ := strings.Cut(hint, " ")
			if does[what] == nil {
				t.Errorf("%s: nobody checks what %q does", name, hint)
				continue
			}
			if k := typedAs[key]; k != "" {
				key = k
			}
			m := at()
			before, real := screen(m), saved(t, realFile(m))
			press(m, key)
			if !does[what](before, m) {
				t.Errorf("%s: %s did not:\n%s", name, hint, screen(m))
			}
			if saved(t, realFile(m)) != real {
				t.Errorf("%s: %s changed the real file", name, hint)
			}
			if !previewing(m) {
				t.Errorf("%s: %s ended the preview", name, hint)
			}
		}
	}
}
