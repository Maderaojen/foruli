package tui

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

// Only the helpers here read what is inside the model; the tests go through them,
// the screen and the saved file.

// dialog is the dialog that is open, or "".
func dialog(m *model) string {
	return map[mode]string{
		placing: "placing", managing: "managing", helping: "helping", offering: "offering", choosing: "choosing",
		commanding: "commanding", asking: "asking", allowing: "allowing", waiting: "waiting",
	}[m.mode]
}

// cursor is the entry it is on, "" on a heading, and the group.
func cursor(m *model) (name, group string) { return m.current() }

func toGroup(m *model, group string) { m.point("", group) }

// marks is the marked entries by name, with spaces between.
func marks(m *model) string { return strings.Join(slices.Sorted(maps.Keys(m.marked)), " ") }

// listed is the entries on the list, whether or not they are in sight.
func listed(m *model) string { return strings.Join(m.shown(), " ") }

func searched(m *model) string { return m.query }

// failed reports whether the view says that something went wrong.
func failed(m *model) bool { return m.bad && m.flash != "" }

// wentTo is the folder that the view was left for.
func wentTo(m *model) string { return m.goTo }

// previewing reports whether a proposal waits to be applied; realFile is what
// it would change.
func previewing(m *model) bool    { return m.draft != nil }
func realFile(m *model) string    { return m.groupsFile() }
func draftFolder(m *model) string { return m.draft.folder }

// eventually waits until ok, for something another process does.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

// start shows a folder with api, app, web and notes.md; app and web are "shop".
func start(t *testing.T) *model {
	t.Helper()
	dir := core.Real(t.TempDir())
	// As short as a person's: ~/001. Before anything is saved, which has ~ in it too.
	t.Setenv("HOME", filepath.Dir(dir))
	t.Setenv("USERPROFILE", filepath.Dir(dir))
	for _, d := range []string{"api/inner", "app", "web"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("hello notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(core.Real(t.TempDir()), "groups.toml")
	if err := (core.Store{File: file}).Add(dir, "shop", []string{"app", "web"}); err != nil {
		t.Fatal(err)
	}
	c, err := core.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	m, err := newModel(Options{Dir: dir, File: file, Config: c, Text: text.New("en")})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	return m
}

var named = map[string]tea.KeyType{
	"enter": tea.KeyEnter, "esc": tea.KeyEsc, "up": tea.KeyUp, "down": tea.KeyDown,
	"left": tea.KeyLeft, "right": tea.KeyRight, "space": tea.KeySpace, "backspace": tea.KeyBackspace, "tab": tea.KeyTab,
	"ctrl+a":   tea.KeyCtrlA,
	"shift+up": tea.KeyShiftUp, "shift+down": tea.KeyShiftDown, "ctrl+r": tea.KeyCtrlR,
	"ctrl+u": tea.KeyCtrlU, "ctrl+z": tea.KeyCtrlZ,
	"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
}

// press sends keys; what is not a key's name is typed. It returns the last command.
func press(m *model, keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		if kind, ok := named[k]; ok {
			msg = tea.KeyMsg{Type: kind}
			if k == "space" {
				msg.Runes = []rune(" ")
			}
		}
		_, cmd = m.Update(msg)
	}
	return cmd
}

func at(t *testing.T, m *model, want string) {
	t.Helper()
	if name, _ := m.current(); name != want {
		t.Errorf("the cursor is on %q, not %q:\n%s", name, want, screen(m))
	}
}

func screen(m *model) string { return ansi.Strip(m.View()) }

func inGroup(t *testing.T, m *model, group string, want ...string) {
	t.Helper()
	c, err := core.Load(m.File)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if s := c.Scope(m.Dir); s != nil {
		for _, g := range s.Groups {
			if g.Name == group {
				got = g.Items
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s has %v, not %v", group, got, want)
	}
}

// again is the view started another time, in the same folder.
func again(t *testing.T, m *model) *model {
	t.Helper()
	c, err := core.Load(m.File)
	if err != nil {
		t.Fatal(err)
	}
	n, err := newModel(Options{Dir: m.Dir, File: m.File, Config: c, Text: m.Text})
	if err != nil {
		t.Fatal(err)
	}
	n.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	return n
}

// settle runs the preview's commands to the end.
func settle(m *model) {
	m.preview.want = previewKey{}
	for cmd := m.refresh(); cmd != nil; {
		msg := cmd()
		if msg == nil {
			return
		}
		_, cmd = m.Update(msg)
	}
}

func pinsOf(t *testing.T, m *model) string {
	t.Helper()
	c, err := core.Load(m.File)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(c.Scope(m.Dir).Pinned, " ")
}

func fileText(t *testing.T, m *model) string {
	t.Helper()
	b, err := os.ReadFile(m.File)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func elsewhere(t *testing.T, m *model, group, item string) {
	t.Helper()
	if err := (core.Store{File: m.File}).Add(m.Dir, group, []string{item}); err != nil {
		t.Fatal(err)
	}
}

// column is where the last sign of line is, in colour or not.
func column(line, sign string) int {
	line = ansi.Strip(line)
	at := strings.LastIndex(line, sign)
	if at < 0 {
		return -1
	}
	return ansi.StringWidth(line[:at])
}
