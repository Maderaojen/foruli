package tui

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/Maderaojen/specula/panel"
	"github.com/Maderaojen/specula/preview"
	"github.com/Maderaojen/specula/ui"

	"github.com/Maderaojen/foruli/internal/columns"
	"github.com/Maderaojen/foruli/internal/core"
)

// grouped is entries of dir in groups, with the pins first when there are any.
// entries is all there is; hidden ones show when asked for or in keep. closed is
// whether the pins show only their heading.
func (o Options) grouped(dir string, entries []core.Entry, keep map[string]bool) (groups []core.Group, closed bool) {
	groups, pins, closed := core.Show(dir, entries, o.Config, core.ShowOptions{Hidden: o.Hidden, Folders: o.Folders, Missing: true, Keep: keep})
	if pins != nil {
		groups = append([]core.Group{*pins}, groups...)
	}
	return groups, closed
}

// inside previews a folder: what it is, in a line or two, and the groups one
// sees after going in.
// It runs in the background, on a copy of the options.
func (o Options) inside(ctx context.Context, path string, w, h int) ([]string, error) {
	dir := core.Real(path)
	entries, err := core.Scan(dir, true)
	info, statErr := os.Stat(dir)
	groups, closed := o.grouped(dir, entries, nil)
	if err != nil || statErr != nil || len(groups) == 0 {
		return panel.Render(ctx, path, w, h) // says what is the matter, or that it is empty
	}
	count, items := 0, 0
	for _, g := range groups {
		if g.Source != core.FromPin { // pins are in a group already
			count++
			items += len(g.Items)
		}
	}
	if closed && groups[0].Source == core.FromPin {
		groups = groups[1:]
	}
	facts := o.summary(count, items) +
		" · " + o.Text.Get("ui-modified", "when", info.ModTime().Format("2006-01-02 15:04"))
	lines := []string{ui.Heading.Render(ui.Trunc(preview.Clean(filepath.Base(path)), w))}
	if about := preview.Clean(core.About(dir, entries)); about != "" && h >= 8 {
		wrapped := strings.Split(ansi.Wrap(about, w, ""), "\n")
		if len(wrapped) > 2 {
			wrapped = []string{wrapped[0], ansi.Truncate(wrapped[1], max(w-1, 0), "") + "…"}
		}
		lines = append(lines, wrapped...)
	}
	lines = append(lines, ui.Faint.Render(ui.Trunc(facts, w)), "")
	lines = append(lines, o.groupLines(dir, groups, w, max(h-len(lines), 0))...)
	return lines[:min(len(lines), h)], ctx.Err()
}

// groupLines shows every group in at most h lines. When that is too little, the
// long groups are shortened first, so the short ones stay whole.
func (o Options) groupLines(dir string, groups []core.Group, w, h int) []string {
	var lines []string
	all := make([][]string, len(groups))
	for i, g := range groups {
		all[i] = o.itemLines(dir, g.Items, w, h)
	}
	each := sort.Search(h, func(n int) bool { // the first number of lines that is too many
		total := 0
		for _, l := range all {
			total += 1 + min(len(l), n+1)
		}
		return total > h
	})
	left := h - len(groups)
	for _, l := range all {
		left -= min(len(l), each)
	}
	for i, g := range groups {
		if each == 0 && len(lines) == h-1 && i < len(groups)-1 {
			return append(lines, ui.Faint.Render(ui.Trunc("…", w)))
		}
		if len(lines) == h {
			return lines
		}
		count := " " + strconv.Itoa(len(g.Items))
		lines = append(lines, headingStyle(g).Render(ui.Trunc(preview.Clean(o.label(g)), w-ui.Width(count)))+ui.Faint.Render(count))
		if len(all[i]) > each {
			lineCount := each
			if left > 0 { // what is over goes to the first groups
				lineCount, left = each+1, left-1
			}
			all[i] = o.itemLines(dir, g.Items, w, lineCount)
		}
		lines = append(lines, all[i]...)
	}
	return lines
}

// itemLines puts items in at most h lines; the last cell says how many are left
// out.
func (o Options) itemLines(dir string, items []core.Item, w, h int) []string {
	if h <= 0 {
		return nil
	}
	const indent = "  "
	w = max(w-len(indent), 1)
	// More than this never fit, however short their names.
	cells := make([]columns.Cell, 0, min(len(items), h*(w/4+1)))
	for _, item := range items[:cap(cells)] {
		cells = append(cells, o.cell(dir, item, w))
	}
	first := func(n int) []string {
		shown := cells[:n:n]
		if n < len(items) {
			more := ui.Trunc(o.Text.Get("ui-more", "count", strconv.Itoa(len(items)-n)), w)
			shown = append(shown, columns.Cell{Text: ui.Faint.Render(more), Width: ui.Width(more)})
		}
		return columns.Lines(shown, w)
	}
	lines := first(len(cells))
	if len(lines) > h {
		n := sort.Search(len(cells), func(n int) bool { return len(first(n+1)) > h })
		lines = first(n)
	}
	for i := range lines {
		lines[i] = indent + lines[i]
	}
	return lines
}

func (o Options) cell(dir string, item core.Item, w int) columns.Cell {
	name, style, note := o.parts(item, func(folder string) int { return core.CountFolders(filepath.Join(dir, folder)) })
	text := style.Render(ui.Trunc(name, w))
	if note != "" && ui.Width(name)+1+ui.Width(note) <= w {
		text += " " + ui.Faint.Render(note)
	}
	return columns.Cell{Text: text, Width: ansi.StringWidth(text)}
}
