package ai

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Maderaojen/foruli/internal/core"
)

// This test program is also the AI tool that the tests ask.
func TestMain(m *testing.M) {
	switch os.Getenv("FAKE_AI") {
	case "":
		os.Setenv("PATH", "") // no test may find an AI tool of this computer
		os.Exit(m.Run())
	case "fail":
		os.Stderr.WriteString("starting\nnot signed in\n")
		os.Exit(3)
	case "hang":
		_ = os.WriteFile(os.Getenv("FAKE_AI_STARTED"), nil, 0o600)
		time.Sleep(time.Minute)
	default:
		os.Stdout.WriteString(os.Getenv("FAKE_AI"))
	}
}

func fake(t *testing.T, says string) Tool {
	t.Helper()
	t.Setenv("FAKE_AI", says)
	tool, err := Own(`"` + os.Args[0] + `" --flag`)
	if err != nil {
		t.Fatal(err)
	}
	return tool
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

var three = []core.Entry{{Name: "chess"}, {Name: "go-game"}, {Name: "taxes"}}

func TestAnswersAreRead(t *testing.T) {
	for name, c := range map[string]struct{ said, want string }{
		"plain":           {`{"groups":[{"name":"Games","items":[1,2]}]}`, "Games:chess,go-game"},
		"text around":     {"Sure!\n```json\n{\"groups\":[{\"name\":\"Games\",\"items\":[2]}]}\n```\nDone {ok}", "Games:go-game"},
		"thinking first":  {`{"groups":[{"name":"A","items":[1]}]} no, {"groups":[{"name":"B","items":[1]}]}`, "B:chess"},
		"names":           {`{"groups":[{"name":"Games","items":["chess","go-game/"]}]}`, "Games:chess,go-game"},
		"not asked about": {`{"groups":[{"name":"Games","items":[0,1,9,1.5,"/etc/passwd",null]}]}`, "Games:chess"},
		"twice":           {`{"groups":[{"name":"A","items":[1]},{"name":"B","items":[1,2]}]}`, "A:chess B:go-game"},
		"same group":      {`{"groups":[{"name":"A","items":[1]},{"name":" A ","items":[3]}]}`, "A:chess,taxes"},
		"odd names":       {`{"groups":[{"name":"\u0000pinned\u001b[2J","items":[1]},{"name":" ","items":[2]}]}`, "pinned [2J:chess"},
		"nothing":         {`{"groups":[]}`, ""},
	} {
		groups, ok := read(c.said, three)
		var got []string
		for _, g := range groups {
			got = append(got, g.Name+":"+strings.Join(g.Items, ","))
		}
		if s := strings.Join(got, " "); !ok || s != c.want {
			t.Errorf("%s: %q, not %q", name, s, c.want)
		}
	}
	for _, said := range []string{"", "I cannot do that", `{"groups": [`, `{"other": 1}`, `{"groups":[{"name":"A","items":["`} {
		if _, ok := read(said, three); ok {
			t.Errorf("%q is no answer", said)
		}
	}
}

func TestAskingATool(t *testing.T) {
	dir := core.Real(t.TempDir())
	groups, err := Ask(context.Background(), fake(t, `{"groups":[{"name":"Games","items":[1]}]}`), Request{Dir: dir, Items: three})
	if err != nil || len(groups) != 1 || groups[0].Items[0] != "chess" {
		t.Error(groups, err)
	}
	_, err = Ask(context.Background(), fake(t, "fail"), Request{Dir: dir, Items: three})
	if e, ok := err.(*core.Error); !ok || !strings.Contains(e.Error(), "ai-failed") {
		t.Error(err)
	}
}

func TestCancellingEndsTheTool(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("FAKE_AI_STARTED", started)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tool, ended := fake(t, "hang"), make(chan error, 1)
	go func() {
		_, err := Ask(ctx, tool, Request{Dir: t.TempDir(), Items: three})
		ended <- err
	}()
	late := time.After(20 * time.Second)
	for wait := time.NewTicker(5 * time.Millisecond); ; {
		select {
		case <-wait.C:
			if _, err := os.Stat(started); err == nil {
				cancel()
			}
		case err := <-ended:
			if err != context.Canceled {
				t.Error(err)
			}
			return
		case <-late:
			t.Fatal("it did not start, or went on")
		}
	}
}

func TestWhatIsSent(t *testing.T) {
	dir := core.Real(t.TempDir())
	outside := core.Real(t.TempDir())
	write(t, filepath.Join(outside, "README.md"), "OUTSIDE\n")
	write(t, filepath.Join(dir, "chess/README.md"), "# Chess\n\nA board game.\n\nSECOND\n")
	write(t, filepath.Join(dir, "chess/package.json"), `{"description":"plays chess","scripts":{"x":"SCRIPT"}}`)
	write(t, filepath.Join(dir, "chess/.env"), "KEY=HIDDEN")
	write(t, filepath.Join(dir, "chess/server.pem"), "PEM")
	write(t, filepath.Join(dir, "chess/src/main.go"), "CODE")
	write(t, filepath.Join(dir, "secrets/README.md"), "INSIDE\n")
	items := []core.Entry{{Name: "chess"}, {Name: "secrets"}}
	if os.Symlink(outside, filepath.Join(dir, "link")) == nil {
		items = append(items, core.Entry{Name: "link"})
		_ = os.Symlink(filepath.Join(outside, "README.md"), filepath.Join(dir, "chess", "notes-link"))
	}
	r := Request{Dir: dir, Items: items, Wishes: []string{"by theme"}, Language: "zh-TW",
		Groups: []core.List{{Name: "已有的", Items: []string{"other"}}}}
	sent := r.text()
	for _, want := range []string{"plays chess", "A board game.", `"src/"`, "by theme", "已有的", "other", "Traditional Chinese", `"secrets"`} {
		if !strings.Contains(sent, want) {
			t.Errorf("no %q in what is sent", want)
		}
	}
	for _, not := range []string{"SECOND", "SCRIPT", "HIDDEN", ".env", "pem", "PEM", "CODE", "main.go", "INSIDE", "OUTSIDE", "notes-link"} {
		if strings.Contains(sent, not) {
			t.Errorf("%q is sent", not)
		}
	}
}

// A cloned repository can hold links to what is hidden or secret in it.
func TestLinksDoNotLeadToWhatIsPrivate(t *testing.T) {
	dir := core.Real(t.TempDir())
	write(t, filepath.Join(dir, "repo/.git/config"), "url = https://TOKEN@host\n")
	write(t, filepath.Join(dir, "repo/passwords/list.txt"), "x")
	write(t, filepath.Join(dir, "repo/docs/guide.md"), "x")
	write(t, filepath.Join(dir, "secrets/README.md"), "INSIDE\n")
	write(t, filepath.Join(dir, "secrets/inner.txt"), "x")
	write(t, filepath.Join(dir, ".ssh/known"), "x")
	for link, to := range map[string]string{
		"repo/README.md": ".git/config", "repo/notes": "passwords", "repo/manual": "docs",
		"docs": "secrets", "keys": ".ssh", "self": ".",
	} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
			t.Skip("no links here")
		}
	}
	sent := Request{Dir: dir, Items: []core.Entry{{Name: "repo"}, {Name: "docs"}, {Name: "keys"}, {Name: "self"}}}.text()
	for _, not := range []string{"TOKEN", "notes/", "INSIDE", "inner.txt", "known", "secrets"} {
		if strings.Contains(sent, not) {
			t.Errorf("%q is sent", not)
		}
	}
	if !strings.Contains(sent, "manual/") {
		t.Error("an ordinary link is left out")
	}
}

func TestOnlyTheNameOfTheFolderIsSent(t *testing.T) {
	parent := core.Real(t.TempDir())
	sent := Request{Dir: filepath.Join(parent, "projects"), Items: three}.text()
	if !strings.Contains(sent, `"folder":"projects"`) || strings.Contains(sent, filepath.Base(parent)) {
		t.Error(sent)
	}
	t.Setenv("HOME", parent)
	t.Setenv("USERPROFILE", parent)
	if sent := (Request{Dir: parent, Items: three}).text(); !strings.Contains(sent, `"folder":"~"`) {
		t.Error(sent)
	}
}

func TestToolsThatMayOpenFilesAreNotTextOnly(t *testing.T) {
	for id, want := range map[string]bool{"claude": true, "llm": true, "codex": false, "copilot": false, "gemini": false, "ollama:any": false} {
		if tool, ok := byID(id); !ok || tool.TextOnly != want {
			t.Errorf("%s: %v", id, tool.TextOnly)
		}
	}
	if copilot, _ := byID("copilot"); !slices.Contains(copilot.args, "--disable-mcp-server=computer-use") {
		t.Error("Copilot could use the whole computer")
	}
}

func TestAPermissionDoesNotFollowALink(t *testing.T) {
	parent := core.Real(t.TempDir())
	sub, other := filepath.Join(parent, "sub"), filepath.Join(parent, "other")
	for _, d := range []string{sub, other} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tool, _ := byID("claude")
	var s Settings
	s.Allow(sub, tool)
	if !s.Allows(sub, tool) {
		t.Fatal("not allowed")
	}
	if err := os.Remove(sub); err != nil {
		t.Fatal(err)
	}
	if os.Symlink(other, sub) != nil {
		t.Skip("no links here")
	}
	if s.Allows(other, tool) || s.Allows(sub, tool) {
		t.Error("the permission went to another folder")
	}
}

func TestManyEntriesStaySmall(t *testing.T) {
	dir := core.Real(t.TempDir())
	var items []core.Entry
	for i := range 300 {
		name := "p" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)
		write(t, filepath.Join(dir, name, "README.md"), strings.Repeat("long text 長文 ", 500)+"\n")
		items = append(items, core.Entry{Name: name})
	}
	if n := len(Request{Dir: dir, Items: items}.text()); n > 2*room {
		t.Errorf("%d bytes", n)
	}
}

func TestPermissionIsForOneFolderAndTool(t *testing.T) {
	a, b := core.Real(t.TempDir()), core.Real(t.TempDir())
	file := filepath.Join(t.TempDir(), "foruli", "ai.toml")
	claude, _ := byID("claude")
	own, _ := Own(`my-ai "two words"`)
	s, err := LoadSettings(file)
	if err != nil || s.Allows(a, claude) {
		t.Fatal(err)
	}
	s.Choose(own)
	s.Allow(a, own)
	if err := s.Save(file); err != nil {
		t.Fatal(err)
	}
	if s, err = LoadSettings(file); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Chosen(); !ok || !got.Is(own) || !slices.Equal(got.args, []string{"my-ai", "two words"}) {
		t.Error(got)
	}
	if !s.Allows(a, own) || s.Allows(b, own) || s.Allows(a, claude) {
		t.Error(s.Allowed)
	}
	s.Allowed[0].Reads = Reads - 1
	if s.Allows(a, own) {
		t.Error("more is read now, so ask again")
	}
	s.Forbid(a, own)
	if len(s.Allowed) != 0 {
		t.Error(s.Allowed)
	}
}

func TestSplit(t *testing.T) {
	for given, want := range map[string][]string{
		`a  b`:                      {"a", "b"},
		`a "" 'x "y"'`:              {"a", "", `x "y"`},
		`"C:\Program Files\ai.exe"`: {`C:\Program Files\ai.exe`},
		`  `:                        nil,
	} {
		if got := split(given); !slices.Equal(got, want) {
			t.Errorf("%s gives %q", given, got)
		}
	}
}

func TestAccountsOfJanus(t *testing.T) {
	bin := t.TempDir()
	for _, name := range []string{"claude", "claude.exe"} {
		if err := os.WriteFile(filepath.Join(bin, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	got := readAccounts([]byte(`[
		{"source":"janus","name":"side project","label":"Side","provider":"claude","state":"ready","new":1},
		{"source":"janus","name":"gone","provider":"claude","state":"missing"},
		{"source":"janus","name":"no program","provider":"codex","state":"ready"},
		{"source":"janus","name":"unknown","provider":"other","state":"ready"},
		{"source":"native","name":"default","provider":"claude","state":"external"}]`))
	if len(got) != 1 || got[0].ID != "janus:claude:side project" || got[0].Name != "Claude Code · Side" ||
		!slices.Equal(got[0].args[:4], []string{"janus", "run", "side project", "--print"}) {
		t.Errorf("%+v", got)
	}
	if got := readAccounts([]byte(`{"error":{"code":"x"}}`)); got != nil {
		t.Error(got)
	}
	s := Settings{Tool: "janus:claude:side project"}
	if _, ok := s.Chosen(); ok {
		t.Error("without Janus its account cannot be used")
	}
	if usual, ok := byID("claude"); !ok || usual.Is(Tool{ID: s.Tool}) {
		t.Error("the usual account is another tool")
	}
}
