package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

func TestNamesCannotControlTheTerminal(t *testing.T) {
	if got := safe("a\x1b[2Jb\n\u202ec照片"); got != `a\u{1b}[2Jb\n\u{202e}c照片` {
		t.Error(got)
	}
}

func TestJSONCannotControlTheTerminal(t *testing.T) {
	const name = "a\u009b2J\u202e\x7f\x1b照片"
	v := view{config: core.Default(), text: text.Of("en"), groups: []core.Group{{Name: name}}}
	out := v.json()
	if strings.ContainsAny(out, "\u009b\u202e\x7f\x1b") || !strings.Contains(out, "照片") {
		t.Errorf("%q", out)
	}
	var back struct{ Groups []struct{ Name string } }
	if err := json.Unmarshal([]byte(out), &back); err != nil || back.Groups[0].Name != name {
		t.Errorf("%v %q", err, back)
	}
}
