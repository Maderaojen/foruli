package columns

import (
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

func TestGrid(t *testing.T) {
	for _, c := range []struct {
		names string
		width int
		want  string
	}{
		{"遊戲 b c d", 12, "  遊戲   c\n  b      d\n"},
		{"aa bb", 0, "  aa\n  bb\n"},
		{"longer-than-the-terminal b", 5, "  longer-than-the-terminal\n  b\n"},
	} {
		var cells []Cell
		for _, n := range strings.Fields(c.names) {
			cells = append(cells, Cell{n, runewidth.StringWidth(n)})
		}
		if got := indented(Lines(cells, c.width-2)); got != c.want {
			t.Errorf("%q", got)
		}
	}
}

// indented is the lines as lsgr prints them.
func indented(lines []string) string {
	return "  " + strings.Join(lines, "\n  ") + "\n"
}
