package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

func TestAnswersToSuggestions(t *testing.T) {
	for _, c := range []struct{ said, groups string }{
		{"y\nn\n", "lab"}, {"YES\nNo\n", "lab"}, {"是\n不要\n", "lab"}, {"ｙ\n\n", "lab"},
		{"q\n", ""}, {"Quit\n", ""}, {"結束\n", ""}, {"", ""},
		{"no\nyes\n", "app"}, {"y\nq\n", "lab"},
		{"?\ny\nn\n", "lab"}, {"？\nhelp\nn\nn\n", ""},
		{"ungrouped\n未分組\nlater\ny\nn\n", "lab"},
		{"\x1b[A\nn\nn\n", ""},
		{" my tests \n圖片\n", "my tests, images"},
	} {
		dir := core.Real(t.TempDir())
		a := &app{file: filepath.Join(t.TempDir(), "groups.toml"), config: core.Default(), text: text.Of("en"), out: &strings.Builder{}}
		a.config.Rules.UngroupedLabel = "later"
		proposals := []core.Proposal{{Name: "lab", ByWord: true, Items: []string{"a", "b"}}, {Name: "app", ByWord: true, Items: []string{"c", "d"}}}
		if err := a.choose(dir, proposals, strings.NewReader(c.said)); err != nil {
			t.Fatal(err)
		}
		saved, err := core.Load(a.file)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		if s := saved.Scope(dir); s != nil {
			for _, g := range s.Groups {
				names = append(names, g.Name)
			}
		}
		if got := strings.Join(names, ", "); got != c.groups {
			t.Errorf("%q saves %q, want %q", c.said, got, c.groups)
		}
		if _, err := os.Stat(a.file); c.groups == "" && err == nil {
			t.Errorf("%q writes a file", c.said)
		}
	}
}
