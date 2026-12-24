package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Maderaojen/specula/preview"
	"github.com/Maderaojen/specula/ui"

	"github.com/Maderaojen/foruli/internal/core"
)

// boxes is how the screen is divided: a header line and an empty one, the list
// and the preview, a line and the bar at the bottom.
type boxes struct {
	listW, listH       int
	previewW, previewH int
}

// Smallest sizes at which a preview is of use next to the list.
const (
	besideWidth = 76
	belowHeight = 18
)

func (m *model) boxes() boxes {
	b := boxes{listW: m.w, listH: max(m.h-4, 1)}
	switch {
	case m.layout == beside && m.w >= besideWidth:
		b.listW = min(m.w*45/100, 60)
		b.previewW, b.previewH = m.w-b.listW-3, b.listH
	case m.layout == below && m.h >= belowHeight:
		all := b.listH
		b.listH = all / 2
		b.previewW, b.previewH = m.w-2, all-b.listH-1
	}
	return b
}

func (m *model) layoutList() {
	m.list.Height = m.boxes().listH
	m.list.Clamp()
	// Do not hide the heading just above the first entry on the page.
	if m.list.Offset == 1 && m.list.Cursor < m.list.Height {
		m.list.Offset = 0
	}
}

func (m *model) View() string {
	m.caret.Store("")
	if m.pager != nil {
		return m.pager.View()
	}
	m.layoutList()
	b := m.boxes()
	body := m.listLines(b)
	switch {
	case b.previewW > 0 && m.layout == beside:
		right := m.previewLines(b)
		for i := range body {
			body[i] += ui.Faint.Render("│") + "  " + right[i]
		}
	case b.previewW > 0:
		body = append(body, ui.Faint.Render(strings.Repeat("─", m.w)))
		for _, l := range m.previewLines(b) {
			body = append(body, "  "+l)
		}
	}
	lines := append([]string{m.header(), ""}, body...)
	lines = append(lines, m.message(), m.bar())
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.w, "…")
	}
	switch m.mode {
	case offering, allowing, helping, choosing, waiting:
		m.caret.Store("")
		box := map[mode]func() []string{
			offering: m.questionBox, allowing: m.questionBox, helping: m.helpBox, choosing: m.chooseBox, waiting: m.waitBox,
		}[m.mode]
		lines, _, _ = m.over(lines, box())
	case placing, managing, commanding, asking:
		box, row, column := map[mode]func() ([]string, int, int){
			placing: m.placeBox, managing: m.manageBox, commanding: m.commandBox, asking: m.askBox,
		}[m.mode]()
		var x, y int
		lines, x, y = m.over(lines, box)
		m.putCaret(x+column, y+row)
	}
	return strings.Join(lines, "\n")
}

// putCaret says where text goes, counted from 0; see output.
func (m *model) putCaret(x, y int) {
	m.caret.Store(ansi.CursorPosition(min(x, m.w-1)+1, max(y, 0)+1))
}

// question is a dialog with a yes and a no, of which m.choice is chosen.
type question struct{ title, body, yes, no string }

// questionLayout is a question for this window: its text, the buttons, and how
// many lines of the text there is room for. It gives up its padding before it
// has to scroll.
func (m *model) questionLayout() (text, buttons []string, rows, padding int) {
	q, w := m.question, m.questionWidth()
	labels := []string{q.yes, q.no}
	for i, label := range labels {
		labels[i] = ui.Faint.Render("  " + label + "  ")
		if i == m.choice {
			labels[i] = ui.Selected.Render("▸ " + label + "  ")
		}
	}
	buttons = strings.Split(ansi.Wrap(strings.Join(labels, " "), w, ""), "\n")
	text = strings.Split(ui.Heading.Render(ansi.Wrap(q.title, w, ""))+"\n\n"+ansi.Wrap(q.body, w, ""), "\n")
	rows = m.h - 1 - 2 - len(buttons) - 1 // the last line, the border, the line above the buttons
	if m.h >= 16 && len(text) <= rows-2 {
		padding, rows = 1, rows-2
	}
	return text, buttons, max(rows, 1), padding
}

// scrolls reports whether a question is too long for the window.
func (m *model) scrolls() bool {
	if m.mode != offering && m.mode != allowing {
		return false
	}
	text, _, rows, _ := m.questionLayout()
	return len(text) > rows
}

// questionBox scrolls by m.scroll; the buttons always stay.
func (m *model) questionBox() []string {
	text, buttons, rows, padding := m.questionLayout()
	m.scroll = min(m.scroll, max(len(text)-rows, 0))
	end := min(m.scroll+rows, len(text))
	more := ""
	if end < len(text) {
		more = "…"
	}
	lines := append(text[m.scroll:end:end], ui.Faint.Render(ui.Fit(more, m.questionWidth())))
	return frame(append(lines, buttons...), padding)
}

// questionWidth is wider than other dialogs, so that all of it is read at once
// in an ordinary terminal.
func (m *model) questionWidth() int { return max(min(m.w-2, 80)-6, 4) }

// count is a number of something. One of it has a text of its own.
func (o Options) count(key string, n int) string {
	if n == 1 {
		return o.Text.Get(key + "-one")
	}
	return o.Text.Get(key, "count", strconv.Itoa(n))
}

func (o Options) summary(groups, items int) string {
	return o.count("ui-groups", groups) + " · " + o.count("ui-items", items)
}

// boxWidth is the room for text in a dialog: without its border and padding.
func (m *model) boxWidth() int { return max(min(m.w-2, 60)-6, 4) }

// box frames a dialog's lines; line i of them is line i+boxTop() of the result.
func (m *model) box(lines []string) []string { return frame(lines, m.boxTop()-1) }

func frame(lines []string, padding int) []string {
	style := ui.Box.BorderForeground(ui.Accent).Padding(padding, 2)
	return strings.Split(style.Render(strings.Join(lines, "\n")), "\n")
}

func (m *model) boxTop() int {
	if m.h < 16 {
		return 1
	}
	return 2
}

// placeBox asks for a group: one of a list that typing narrows, or a new one.
func (m *model) placeBox() (box []string, row, column int) {
	var labels []string
	for _, c := range m.choices(m.name) {
		label := preview.Clean(c.label)
		if c.isNew {
			label = m.Text.Get("ui-new-group", "name", label)
		}
		labels = append(labels, label)
	}
	// As high as the whole list, so the box keeps its size while typing.
	rows := min(max(len(m.choices(""))+1, 3), 10)
	return m.inputBox(m.Text.Get("ui-place-title"), preview.Clean(m.short(m.chosen())), m.Text.Get("ui-place-hint"), labels, rows)
}

// manageBox changes a group itself.
func (m *model) manageBox() (box []string, row, column int) {
	labels := []string{m.Text.Get("ui-rename"), m.Text.Get("ui-dissolve")}
	return m.inputBox(m.Text.Get("ui-manage-title"), preview.Clean(m.Text.Group(m.managed)), m.Text.Get("ui-name-hint"), labels, 2)
}

// inputBox is a dialog with a text, m.name, and choices, of which m.choice is
// chosen. What is wrong with the text is said above it. row and column are where
// the text goes.
func (m *model) inputBox(title, about, hint string, choices []string, rows int) (box []string, row, column int) {
	w := m.boxWidth()
	input, at := field(m.name, hint, w-2)
	under := ui.Faint.Render(ui.Trunc(about, w))
	if m.flash != "" {
		under = ui.Bad.Render(ui.Trunc(preview.Clean(m.flash), w))
	}
	lines := []string{
		ui.Heading.Render(ui.Trunc(title, w)),
		under,
		"",
		ui.Key.Render("› ") + input,
		"",
	}
	if m.boxTop() == 1 {
		lines = []string{lines[0], lines[1], lines[3]}
	}
	row = m.boxTop() + len(lines) - 1
	if m.boxTop() == 2 {
		row--
	}
	rows = min(rows, max(m.h-2-2*m.boxTop()-len(lines), 1))
	list := ui.List{Cursor: m.choice, N: len(choices), Height: rows}
	list.Clamp()
	start, end := list.Visible()
	for i := start; i < end; i++ {
		if i == m.choice {
			lines = append(lines, ui.Selected.Render(ui.Fit("▸ "+choices[i], w)))
		} else {
			lines = append(lines, ui.Fit("  "+choices[i], w))
		}
	}
	for i := end - start; i < rows; i++ {
		lines = append(lines, strings.Repeat(" ", w))
	}
	// Border and padding are 3 wide, the sign before the text 2.
	return m.box(lines), row, 3 + 2 + at
}

// helpBox has every key. In a low window it scrolls, by m.scroll.
func (m *model) helpBox() []string {
	t := func(key string) string { return m.Text.Get(key) }
	keys := [][2]string{
		{t("key-text"), t("key-search")}, {"a|b", t("key-either")}, {".", t("key-hidden")},
		{"↑ ↓", t("key-move")}, {"→ ←", t("key-in-out")}, {"Enter", t("key-enter")},
		{"Space", t("key-mark")}, {"Ctrl+A", t("key-mark-all")}, {"Shift+↑ ↓", t("key-shift")}, {"*", t("key-ai")},
		{"Ctrl+Z", t("key-undo")}, {"Tab", t("key-preview")}, {"Ctrl+R", t("key-reload")}, {"Esc", t("key-esc")},
	}
	w, wide := m.boxWidth(), 0
	for _, k := range keys {
		wide = max(wide, ui.Width(k[0]))
	}
	wide = min(wide, w/2)
	var all []string
	for _, k := range keys {
		for i, l := range strings.Split(ansi.Wrap(k[1], max(w-wide-2, 1), ""), "\n") {
			key := ""
			if i == 0 {
				key = k[0]
			}
			all = append(all, ui.Key.Render(ui.Fit(key, wide))+"  "+ui.Fit(l, w-wide-2))
		}
	}
	lines := []string{ui.Heading.Render(ui.Fit(t("ui-keys-title"), w)), ""}
	if m.boxTop() == 1 {
		lines = lines[:1]
	}
	rows := max(m.h-2-2*m.boxTop()-len(lines), 1)
	m.scroll = min(m.scroll, max(len(all)-rows, 0))
	return m.box(append(lines, all[m.scroll:min(m.scroll+rows, len(all))]...))
}

// over draws box in the middle of lines, which turn faint. The last line, with
// the keys, stays. A window too low for the box shows its end: the buttons.
// x and y are where the box starts.
func (m *model) over(lines, box []string) (out []string, x, y int) {
	last := len(lines) - 1
	cut := max(len(box)-last, 0)
	box = box[cut:]
	w := ansi.StringWidth(box[0])
	x, y = max((m.w-w)/2, 0), (last-len(box))/2
	for i, l := range lines[:last] {
		plain := ansi.Strip(l)
		if i < y || i >= y+len(box) {
			lines[i] = ui.Faint.Render(plain)
			continue
		}
		plain = ui.Fit(plain, m.w)
		left := ui.Fit(ansi.Truncate(plain, x, ""), x)
		right := ansi.TruncateLeft(plain, x+w, "")
		lines[i] = ui.Faint.Render(left) + box[i-y] + ui.Faint.Render(ansi.Truncate(right, max(m.w-x-w, 0), ""))
	}
	return lines, x, y - cut
}

// header is where one is and what is searched for: typing goes here.
func (m *model) header() string {
	groups, items := m.counts()
	right := "  " + m.summary(groups, items)
	if m.draft != nil {
		right = "  " + m.Text.Get("ai-draft", "changes", m.count("ai-changes", m.draft.changes))
	}
	if len(m.marked) > 0 {
		right = "  " + m.Text.Get("ui-marked", "count", strconv.Itoa(len(m.marked))) + " ·" + right[1:]
	}
	const sign, least = "  › ", 14 // the least room to type in
	if m.w-ui.Width(right) < 40 {
		right = ""
	}
	path := preview.Clean(m.path)
	// The end of a long path says more than its start.
	room := max(m.w-ui.Width(right)-ui.Width(sign)-max(least, min(ui.Width(m.query)+1, m.w/3)), 3)
	if over := ui.Width(path) - room; over > 0 {
		path = ansi.TruncateLeft(path, over+1, "…")
	}
	start := ui.Width(path) + ui.Width(sign)
	input, at := field(m.query, m.Text.Get("ui-search-hint"), max(m.w-start-ui.Width(right), 2))
	m.putCaret(start+at, 0)
	return lipgloss.NewStyle().Bold(true).Render(path) + ui.Key.Render(sign) + input + ui.Faint.Render(right)
}

func (m *model) listLines(b boxes) []string {
	lines := make([]string, 0, b.listH)
	start, end := m.list.Visible()
	for i := start; i < end; i++ {
		lines = append(lines, m.rowLine(i, b.listW-1)+" ")
	}
	if len(m.rows) == 0 {
		key := "empty"
		if m.query != "" {
			key = "ui-nothing-found"
		}
		lines = append(lines, "  "+ui.Faint.Render(ui.Fit(m.Text.Get(key), b.listW-2)))
	}
	for len(lines) < b.listH {
		lines = append(lines, strings.Repeat(" ", b.listW))
	}
	return lines
}

func (m *model) rowLine(i, w int) string {
	r := m.rows[i]
	g := m.groups[r.group]
	selected := i == m.list.Cursor
	if r.item == divider {
		return "  " + ui.Faint.Render(strings.Repeat("─", max(w-4, 0))) + "  "
	}
	if r.item == heading {
		sign := "▾ "
		if m.folded[g.Name] && m.query == "" {
			sign = "▸ "
		}
		name, count := sign+preview.Clean(m.label(g)), " "+strconv.Itoa(m.found(g))
		if selected {
			return ui.Selected.Render(ui.Fit(name+count, w))
		}
		name = ui.Trunc(name, w-ui.Width(count))
		return headingStyle(g).Render(name) + ui.Faint.Render(ui.Fit(count, w-ui.Width(name)))
	}

	item := g.Items[r.item]
	mark := "    "
	if m.isChanged(g, item.Name) {
		mark = "  + "
	}
	if m.marked[item.Name] {
		mark = "  ● "
	}
	name, style, note := m.parts(item, func(folder string) int { return m.counted[folder] })
	if note != "" {
		note = "  " + note
	}
	if selected {
		return ui.Selected.Render(ui.Fit(mark+name+note, w))
	}
	name = ui.Trunc(name, w-ui.Width(mark))
	left := w - ui.Width(mark) - ui.Width(name)
	return ui.Key.Render(mark) + style.Render(name) + ui.Faint.Render(ui.Fit(note, left))
}

// headingStyle sets the pins apart from the groups.
func headingStyle(g core.Group) lipgloss.Style {
	if g.Source == core.FromPin {
		return ui.Warning
	}
	return ui.Heading
}

// parts is how an entry is written: its name, how that looks, and a note. inside
// is how many folders are in a folded one.
func (o Options) parts(item core.Item, inside func(folder string) int) (name string, style lipgloss.Style, note string) {
	name, style = preview.Clean(item.Name), lipgloss.NewStyle()
	switch item.Kind {
	case core.Folder:
		name += "/"
	case core.File, core.BrokenLink, core.Unreadable:
		style = ui.Faint
	case core.Missing:
		style = ui.Faint.Strikethrough(true)
	}
	return name, style, preview.Clean(o.Text.Note(item, inside))
}

// previewLines fills the preview's box exactly.
func (m *model) previewLines(b boxes) []string {
	var lines []string
	p := &m.preview
	if p.want.path == "" {
		if len(m.rows) > 0 && m.item() == nil {
			g := m.groups[m.rows[m.list.Cursor].group]
			lines = []string{ui.Heading.Render(ui.Trunc(preview.Clean(m.label(g)), b.previewW)), ""}
			for _, i := range g.Items {
				lines = append(lines, ui.Faint.Render(ui.Trunc(preview.Clean(i.Name), b.previewW)))
			}
		}
	} else if p.have == p.want {
		lines = p.lines
	} // else: nothing for the blink it takes, not the last file under a new name
	out := make([]string, b.previewH)
	for i := range out {
		if i < len(lines) {
			out[i] = ansi.Truncate(lines[i], b.previewW, "…")
		}
	}
	return out
}

// message is the line above the keys: what just happened.
func (m *model) message() string {
	if m.flash == "" && m.draft != nil {
		return ui.Warning.Render(m.Text.Get("ai-not-saved"))
	}
	if m.mode == commanding {
		return "" // its dialog says it
	}
	if m.bad {
		return ui.Bad.Render(preview.Clean(m.flash))
	}
	return ui.Good.Render(preview.Clean(m.flash))
}

// bar is the last line: the keys that apply now, and nothing else.
func (m *model) bar() string {
	t := func(key string) string { return m.Text.Get(key) }
	switch m.mode {
	case placing:
		return m.help("↑↓", t("ui-choose"), "Enter", t("ui-confirm"), "Esc", t("ui-cancel"))
	case managing:
		return m.help("↑↓", t("ui-choose"), "Enter", t("ui-confirm"), "Esc", t("ui-cancel"))
	case helping:
		return m.help("↑↓", t("ui-scroll"), "Esc", t("ui-close"))
	case choosing, asking:
		return m.help("↑↓", t("ui-choose"), "Enter", t("ui-confirm"), "Esc", t("ui-cancel"))
	case commanding:
		return m.help("Enter", t("ui-confirm"), "Esc", t("ui-cancel"))
	case waiting:
		return m.help("Esc", t("ui-cancel"))
	case offering, allowing:
		if m.scrolls() {
			return m.help("↑↓", t("ui-scroll"), "←→", t("ui-choose"), "Enter", t("ui-confirm"), "Esc", t("ui-cancel"))
		}
		return m.help("←→", t("ui-choose"), "Enter", t("ui-confirm"), "Esc", t("ui-cancel"))
	}
	esc := t("ui-quit")
	switch {
	case m.query != "":
		esc = t("ui-clear")
	case len(m.marked) > 0:
		esc = t("ui-unmark")
	case m.draft != nil:
		esc = t("ai-leave")
	}
	mark := func(names []string, key string) string {
		if len(names) > 0 && m.allMarked(names) {
			key = "ui-unmark"
		}
		return m.Text.Get(key)
	}
	var keys []string
	heading := m.item() == nil
	switch {
	case len(m.rows) == 0 && len(m.marked) == 0:
	case len(m.marked) > 0:
		keys = []string{"Enter", t("ui-place"), "Space", mark(m.markable(), "ui-mark")}
	case heading:
		keys = []string{"←→", t("ui-fold"), "Space", t("ui-mark-group")}
		g := m.groups[m.rows[m.list.Cursor].group]
		if own(g) || g.Source == core.FromPrefix {
			keys = append([]string{"Enter", t("ui-manage")}, keys...)
		}
		if own(g) {
			keys = append(keys, "Shift+↑↓", t("ui-reorder"))
		}
	case m.draft != nil:
		keys = []string{"Space", t("ui-mark")}
	default:
		keys = []string{"Enter", m.enterText(), "←→", t("ui-in-out"), "Space", t("ui-mark")}
	}
	if m.draft != nil {
		keys = append([]string{"*", t("ai-decide")}, keys...)
	}
	if len(m.rows) > 0 && (m.query != "" || len(m.marked) > 0) {
		keys = append(keys, "Ctrl+A", mark(m.shown(), "ui-mark-all"))
	}
	if chosen := m.chosen(); len(chosen) > 0 {
		if m.pinned(chosen) {
			keys = append(keys, "Shift+↓", t("ui-unpin"))
		} else {
			keys = append(keys, "Shift+↑", t("ui-pin"))
		}
	}
	if m.draft == nil && len(m.rows) > 0 {
		keys = append(keys, "*", t("ai-key"))
	}
	return m.help(append(keys, "Tab", t("ui-preview"), "?", t("ui-help"), "Esc", esc)...)
}

func (m *model) enterText() string {
	if item := m.item(); item != nil && item.Kind != core.Folder {
		return m.Text.Get("ui-open")
	}
	return m.Text.Get("ui-go")
}

// help is ui.Help for the width there is. The last key, the way out, always
// stays; those before it give way from the right.
func (m *model) help(pairs ...string) string {
	last := len(pairs) - 2
	if last >= 4 && pairs[last-2] == "?" { // where the keys that gave way are
		last -= 2
	}
	for n := last; n > 0; n -= 2 {
		line := ui.Help(append(append([]string{}, pairs[:n]...), pairs[last:]...)...)
		if ansi.StringWidth(line) <= m.w {
			return line
		}
	}
	return ui.Help(pairs[len(pairs)-2:]...)
}
