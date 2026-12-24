package tui

import (
	"bytes"
	"os"
	"strings"
	"sync/atomic"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"github.com/Maderaojen/specula/ui"
)

// keyName is the key that was pressed, or "" for text. Several characters at once,
// from an input method or pasted, are text, also when they spell "left".
func keyName(msg tea.KeyMsg) string {
	if msg.Type == tea.KeyRunes && (len(msg.Runes) > 1 || msg.Paste) {
		return ""
	}
	return msg.String()
}

// typed is s after a key: text is added and removed at its end only, because
// the arrow keys belong to the list.
func typed(s string, msg tea.KeyMsg) string {
	switch keyName(msg) {
	case "backspace", "ctrl+h":
		last := ""
		for g := uniseg.NewGraphemes(s); g.Next(); {
			last = g.Str()
		}
		return strings.TrimSuffix(s, last)
	case "ctrl+w", "alt+backspace":
		s = strings.TrimRight(s, " ")
		return s[:strings.LastIndex(s, " ")+1]
	case "ctrl+u":
		return ""
	}
	if (msg.Type != tea.KeyRunes && msg.Type != tea.KeySpace) || msg.Alt {
		return s
	}
	for _, r := range msg.Runes { // also what is pasted
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			r = ' '
		}
		if r != ' ' || s != "" { // nothing starts with a space
			s += string(r)
		}
	}
	return s
}

// field draws s, or the hint when there is none, with a cursor, exactly w wide.
// at is the column of the cursor.
func field(s, hint string, w int) (drawn string, at int) {
	if over := ui.Width(s) + 1 - w; over > 0 {
		s = ansi.TruncateLeft(s, over+1, "…")
	}
	at = ui.Width(s)
	rest := ""
	if s == "" {
		rest = hint
	}
	// Colours last: ui.Fit would count them as text.
	return s + lipgloss.NewStyle().Reverse(true).Render(" ") + ui.Faint.Render(ui.Fit(rest, w-at-1)), at
}

// output is the terminal. After each frame it puts the terminal's own cursor
// where text goes: that is where input methods (注音, 拼音, かな) show what is
// being composed. Bubble Tea v1 leaves it on the last line.
type output struct {
	*os.File
	caret *atomic.Value // the escape sequence that moves it there, or ""
}

func (o output) Write(b []byte) (int, error) {
	at, _ := o.caret.Load().(string)
	// A frame starts at the top left; other writes are not ours to add to.
	if at == "" || !bytes.HasPrefix(b, []byte(ansi.CursorHomePosition)) {
		return o.File.Write(b)
	}
	n, err := o.File.Write(append(b[:len(b):len(b)], at...))
	return min(n, len(b)), err
}
