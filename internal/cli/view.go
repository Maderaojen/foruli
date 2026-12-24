package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/mattn/go-runewidth"
	"golang.org/x/term"

	"github.com/Maderaojen/foruli/internal/columns"
	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

const (
	heading = "\x1b[1;38;5;109m"
	pinned  = "\x1b[1;38;5;179m"
	dim     = "\x1b[2m"
	gone    = "\x1b[2;9m"
	off     = "\x1b[0m"

	// jsonVersion is the version of the JSON output.
	jsonVersion = 1
)

func init() {
	// Lines and dots are one cell wide whatever the system's language.
	runewidth.DefaultCondition.EastAsianWidth = false
}

type view struct {
	dir    string
	groups []core.Group
	text   *text.Text
	config *core.Config
	pins   *core.Group // or nil
	closed bool        // show only the heading of the pins
}

func (v view) label(g core.Group) string { return v.text.Label(g, v.config) }

// safe keeps a name from moving the cursor, recolouring or retitling the terminal.
func safe(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case controls(r):
			fmt.Fprintf(&b, `\u{%x}`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func controls(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }

func safeLines(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = safe(lines[i])
	}
	return strings.Join(lines, "\n")
}

func (v view) full(onePerLine bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s%s%s\n", dim, safe(core.Short(v.dir)), off)
	if len(v.groups) == 0 {
		fmt.Fprintf(&b, "\n%s\n", v.text.Get("empty"))
	}
	width := 0
	if !onePerLine {
		width, _, _ = term.GetSize(int(os.Stdout.Fd()))
		width -= 2
	}
	groups := v.groups
	if v.pins != nil {
		groups = append([]core.Group{*v.pins}, groups...)
	}
	for _, g := range groups {
		style := heading
		if g.Source == core.FromPin {
			style = pinned
		}
		fmt.Fprintf(&b, "\n%s%s%s", style, safe(v.label(g)), off)
		if g.Source == core.FromPin && v.closed {
			fmt.Fprintf(&b, " %s%d%s\n", dim, len(g.Items), off)
			continue
		}
		b.WriteByte('\n')
		cells := make([]columns.Cell, len(g.Items))
		for i, item := range g.Items {
			cells[i] = v.cell(item)
		}
		for _, line := range columns.Lines(cells, width) {
			b.WriteString("  " + line + "\n")
		}
	}
	return b.String()
}

func (v view) cell(item core.Item) columns.Cell {
	name, style := safe(item.Name), ""
	switch item.Kind {
	case core.Folder:
		name += "/"
	case core.BrokenLink, core.Unreadable:
		style = dim
	case core.Missing:
		style = gone
	}
	c := columns.Cell{Text: style + name + off, Width: runewidth.StringWidth(name)}
	note := safe(v.text.Note(item, func(folder string) int { return core.CountFolders(filepath.Join(v.dir, folder)) }))
	if note != "" {
		c.Text += " " + dim + note + off
		c.Width += 1 + runewidth.StringWidth(note)
	}
	return c
}

func (v view) counts() string {
	wide := 0
	for _, g := range v.groups {
		wide = max(wide, runewidth.StringWidth(safe(v.label(g))))
	}
	var b strings.Builder
	for _, g := range v.groups {
		label := safe(v.label(g))
		fmt.Fprintf(&b, "%s%s%s%s  %d\n", heading, label, off, strings.Repeat(" ", wide-runewidth.StringWidth(label)), len(g.Items))
	}
	return b.String()
}

func (v view) names(terminal bool) string {
	var b strings.Builder
	for _, g := range v.groups {
		for _, i := range g.Items {
			if terminal {
				b.WriteString(safe(i.Name) + "\n")
			} else {
				b.WriteString(i.Name + "\n")
			}
		}
	}
	return b.String()
}

func (v view) json() string {
	type item struct {
		Name   string   `json:"name"`
		Kind   string   `json:"kind"`
		Folded []string `json:"folded"`
	}
	type group struct {
		Name   string `json:"name"`
		Label  string `json:"label"`
		Source string `json:"source"`
		Items  []item `json:"items"`
	}
	kinds := map[core.Kind]string{core.Folder: "folder", core.File: "file", core.BrokenLink: "broken-link", core.Unreadable: "unreadable", core.Missing: "missing"}
	sources := map[core.Source]string{core.FromScope: "scope", core.FromGlobal: "global", core.FromPrefix: "prefix", core.FromNothing: "ungrouped", core.FromType: "files"}
	all := struct {
		Version int      `json:"version"`
		Path    string   `json:"path"`
		Pinned  []string `json:"pinned"`
		Groups  []group  `json:"groups"`
	}{jsonVersion, v.dir, []string{}, []group{}}
	if v.pins != nil {
		for _, i := range v.pins.Items {
			all.Pinned = append(all.Pinned, i.Name)
		}
	}
	for _, g := range v.groups {
		out := group{g.Name, v.label(g), sources[g.Source], []item{}}
		for _, i := range g.Items {
			folded := []string{}
			for _, f := range i.Folded {
				folded = append(folded, f.Name)
			}
			out.Items = append(out.Items, item{i.Name, kinds[i.Kind], folded})
		}
		all.Groups = append(all.Groups, out)
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	_ = e.Encode(all) // strings and numbers only: cannot fail
	// The encoder leaves these as they are, and some terminals act on them.
	var out strings.Builder
	for _, r := range b.String() {
		if r >= 0x7f && controls(r) {
			fmt.Fprintf(&out, `\u%04x`, r)
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}
