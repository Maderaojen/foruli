package tui

import (
	"slices"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Maderaojen/specula/preview"

	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

// chosen is what m and x act on: the marked entries, or the one at the cursor.
func (m *model) chosen() []string {
	var names []string
	for _, g := range m.groups {
		for _, i := range g.Items {
			if m.marked[i.Name] && !slices.Contains(names, i.Name) {
				names = append(names, i.Name)
			}
		}
	}
	if item := m.item(); len(names) == 0 && item != nil {
		names = append(names, item.Name)
	}
	return names
}

// own reports whether g is written in the file for this folder.
func own(g core.Group) bool { return g.Source == core.FromScope }

// members is all that is in a group, also what the search or . leaves out.
func (m *model) members(group string) []string {
	o := m.Options
	o.Hidden, o.Folders = true, false
	groups, _ := o.grouped(m.Dir, m.entries, nil)
	var names []string
	for _, g := range groups {
		if g.Name == group {
			for _, i := range g.Items {
				names = append(names, i.Name)
			}
		}
	}
	return names
}

// manageKey: typing changes the name; the two choices are to keep it and to
// dissolve the group.
func (m *model) manageKey(msg tea.KeyMsg) tea.Cmd {
	switch keyName(msg) {
	case "esc":
		m.mode = browsing
	case "up", "down", "tab", "shift+tab":
		m.choice = 1 - m.choice
	case "enter":
		m.mode = browsing
		if m.choice == 1 {
			m.dissolve()
		} else {
			m.rename()
		}
	default:
		if name := typed(m.name, msg); name != m.name {
			m.name, m.choice = name, 0
		}
	}
	return nil
}

func (m *model) rename() {
	old := m.Text.Group(m.managed)
	to := strings.TrimSpace(m.name)
	if to == "" || to == old {
		return
	}
	name, ok := text.GroupNamed(to, m.Config)
	o := m.Options
	o.Hidden = true
	groups, _ := o.grouped(m.Dir, m.entries, nil)
	if !ok || slices.ContainsFunc(groups, func(g core.Group) bool { return g.Name == name }) {
		m.say(true, "ui-name-taken", "group", to)
		return
	}
	items := m.members(m.managed)
	if !m.storable(items) {
		return
	}
	if err := m.store().RenameGroup(m.Dir, m.managed, name, items); err != nil {
		m.fail(err)
		return
	}
	m.folded[name] = m.folded[m.managed]
	m.readGroups()
	m.arrange()
	m.point("", name)
	m.done("ui-renamed", "from", old, "to", to)
}

func (m *model) dissolve() {
	if err := core.TakeOut(m.store(), m.Config, m.Dir, m.members(m.managed)); err != nil {
		m.fail(err)
		return
	}
	m.readGroups()
	m.arrange()
	m.done("ui-dissolved", "group", m.Text.Group(m.managed))
}

// moveGroup swaps the group under the cursor with the one above or below it.
func (m *model) moveGroup(up bool) {
	var names []string
	for _, g := range m.groups {
		if own(g) {
			names = append(names, g.Name)
		}
	}
	_, name := m.current()
	at := slices.Index(names, name)
	if at < 0 {
		m.say(true, "ui-fixed-order")
		return
	}
	to := at + 1
	if up {
		to = at - 1
	}
	if to < 0 || to >= len(names) {
		return // at the end already
	}
	if err := m.store().MoveGroup(m.Dir, name, names[to], !up); err != nil {
		m.fail(err)
		return
	}
	m.readGroups()
	m.arrange()
	m.point("", name)
	m.done("ui-group-moved", "group", m.Text.Group(name))
}

// done says what was changed, and that it can be taken back.
func (m *model) done(key string, pairs ...string) {
	m.say(false, key, pairs...)
	m.flash += "  ·  Ctrl+Z " + m.Text.Get("ui-undo")
}

func (m *model) takeBack() {
	at := len(m.undo) - 1
	for at >= 0 && m.undo[at].Quiet {
		at--
	}
	if at < 0 {
		m.say(true, "ui-nothing-to-undo")
		return
	}
	one := m.undo[at]
	err := core.Store{File: m.File}.Restore(one.Before, m.undo[len(m.undo)-1].After)
	if failed, ok := err.(*core.Error); ok && failed.Code == "undo-changed" {
		m.undo = nil // what is there now is someone else's, as is undo.json
	} else if err == nil {
		m.undo = m.undo[:at]
		m.remember()
	}
	m.readGroups()
	m.arrange()
	if err != nil {
		m.fail(err)
		return
	}
	if one.Dir != m.Dir { // show what has changed
		m.visit(one.Dir, "")
	}
	if !m.bad || m.flash == "" {
		m.say(false, "ui-undone")
	}
}

type choice struct {
	name  string
	label string
	isNew bool
	none  bool // out of every group
}

// choices are the groups that fit what is typed, then a new one of that name.
func (m *model) choices(typed string) []choice {
	typed = strings.TrimSpace(typed)
	var out []choice
	exact := false
	add := func(name string) {
		label := m.Text.Group(name)
		if slices.ContainsFunc(out, func(c choice) bool { return c.name == name }) || !strings.Contains(strings.ToLower(label), strings.ToLower(typed)) {
			return
		}
		exact = exact || label == typed
		out = append(out, choice{name: name, label: label})
	}
	if m.lastGroup != "" {
		add(m.lastGroup)
	}
	if s := m.scope; s != nil {
		for _, g := range s.Groups {
			add(g.Name)
		}
	}
	for _, g := range m.groups {
		if g.Source.Grouped() {
			add(g.Name)
		}
	}
	// The name typed in full comes first.
	slices.SortStableFunc(out, func(a, b choice) int {
		switch {
		case a.label == typed && b.label != typed:
			return -1
		case b.label == typed && a.label != typed:
			return 1
		}
		return 0
	})
	if typed != "" && !exact {
		if name, ok := text.GroupNamed(typed, m.Config); ok {
			out = append(out, choice{name: name, label: typed, isNew: true})
		}
	}
	none := m.Text.Get("ui-no-group")
	if typed == "" && len(m.inGroups()) > 0 { // last, so one ↑ away
		out = append(out, choice{label: none, none: true})
	}
	return out
}

func (m *model) place(group string) {
	names := m.chosen()
	// Those that are there already keep their place in it.
	there := slices.IndexFunc(m.groups, func(g core.Group) bool { return own(g) && g.Name == group })
	move := names
	if there >= 0 {
		move = slices.DeleteFunc(slices.Clone(names), func(n string) bool {
			return slices.ContainsFunc(m.groups[there].Items, func(i core.Item) bool { return i.Name == n })
		})
	}
	if len(move) == 0 {
		m.changed(names)
		m.say(false, "ui-already-there", "items", m.short(names), "group", m.Text.Group(group))
		return
	}
	if !m.storable(move) {
		return
	}
	if err := m.store().Add(m.Dir, group, move); err != nil {
		m.fail(err)
		return
	}
	m.lastGroup = group
	m.changed(names)
	m.done("added", "items", m.short(move), "group", m.Text.Group(group))
}

// storable says so when the file cannot hold one of names.
func (m *model) storable(names []string) bool {
	for _, n := range names {
		if !utf8.ValidString(n) {
			m.fail(core.Fail("item-name", "item", preview.Clean(n)))
			return false
		}
	}
	return true
}

// pinned reports whether every one of names is pinned here.
func (m *model) pinned(names []string) bool {
	s := m.scope
	return s != nil && !slices.ContainsFunc(names, func(n string) bool { return !slices.Contains(s.Pinned, n) })
}

// pin pins the chosen entries, or takes their pins away.
func (m *model) pin(on bool) {
	names := m.chosen()
	if len(names) == 0 {
		m.say(true, "ui-choose-first")
		return
	}
	// Those that are as asked already stay as they are, in their place.
	change := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return m.pinned([]string{n}) == on })
	if len(change) == 0 {
		if on {
			m.say(false, "ui-pinned", "items", m.short(names))
		} else {
			m.say(false, "ui-not-pinned", "items", m.short(names))
		}
		return
	}
	names = change
	if !m.storable(names) {
		return
	}
	if err := m.store().Pin(m.Dir, names, on); err != nil {
		m.fail(err)
		return
	}
	if _, group := m.current(); group == core.Pinned && !on {
		m.changed(names) // what was under the cursor is gone from there
	} else {
		clear(m.marked)
		m.readGroups()
		m.arrange()
	}
	if on {
		m.done("ui-pinned", "items", m.short(names))
	} else {
		m.done("ui-unpinned", "items", m.short(names))
	}
}

// readGroups reads what was just saved.
func (m *model) readGroups() {
	c, err := core.Load(m.File)
	if err != nil {
		m.fail(err)
		return
	}
	m.Config = c
}

// inGroups is those of the chosen entries that can be taken out of a group.
func (m *model) inGroups() []string {
	chosen := m.chosen()
	var names []string
	for _, g := range m.groups {
		if !g.Source.Grouped() {
			continue
		}
		for _, i := range g.Items {
			if slices.Contains(chosen, i.Name) {
				names = append(names, i.Name)
			}
		}
	}
	return names
}

func (m *model) takeOut() {
	names := m.inGroups()
	if err := core.TakeOut(m.store(), m.Config, m.Dir, names); err != nil {
		m.fail(err)
		return
	}
	m.changed(names)
	m.done("removed", "items", m.short(names))
}

func (m *model) short(names []string) string {
	if len(names) > 3 {
		return m.count("ui-items", len(names))
	}
	return strings.Join(names, ", ")
}

// changed reads the saved groups and leaves the cursor on what was next, so a
// long list can be worked through from top to bottom.
func (m *model) changed(names []string) {
	next, group := "", ""
	for _, r := range m.rows[min(m.list.Cursor, len(m.rows)):] {
		if r.item >= 0 {
			if n := m.groups[r.group].Items[r.item].Name; !slices.Contains(names, n) {
				next, group = n, m.groups[r.group].Name
				break
			}
		}
	}
	clear(m.marked)
	m.readGroups()
	m.arrange()
	m.point(next, group)
}
