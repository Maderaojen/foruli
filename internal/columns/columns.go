// Package columns puts names next to each other, like ls.
package columns

import "strings"

// Cell is one name: its text, which may carry colours, and its width in cells.
type Cell struct {
	Text  string
	Width int
}

const gap = 3

// Lines goes down, then across, in as few lines as width allows; one cell per
// line when not even two fit.
func Lines(cells []Cell, width int) []string {
	widths := func(rows int) (w []int) {
		for i, c := range cells {
			if i%rows == 0 {
				w = append(w, 0)
			}
			w[i/rows] = max(w[i/rows], c.Width)
		}
		return w
	}
	rows := 1
	for ; rows < len(cells); rows++ {
		total := -gap
		for _, w := range widths(rows) {
			total += w + gap
		}
		if total <= width {
			break
		}
	}
	wide := widths(rows)
	var lines []string
	for row := range min(rows, len(cells)) {
		var b strings.Builder
		for i := row; i < len(cells); i += rows {
			b.WriteString(cells[i].Text)
			if i+rows < len(cells) {
				b.WriteString(strings.Repeat(" ", wide[i/rows]-cells[i].Width+gap))
			}
		}
		lines = append(lines, b.String())
	}
	return lines
}
