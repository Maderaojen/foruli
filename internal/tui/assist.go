package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Maderaojen/specula/preview"
	"github.com/Maderaojen/specula/ui"

	"github.com/Maderaojen/foruli/internal/ai"
	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

// assist is grouping with an AI tool: choose it, say what is wanted, allow it to
// know about the folder, wait. What it proposes becomes a draft.
type assist struct {
	settings *ai.Settings
	tools    []ai.Tool // to choose from
	tool     ai.Tool
	allowed  bool         // to know about this folder
	lost     bool         // the tool that was chosen cannot be used any more
	scope    []core.Entry // what to put in groups
	keptOut  int          // entries without a group that are not in scope: they were taken out
	wishes   []string     // what was asked for so far
	typed    string       // kept when something goes wrong

	since  time.Time
	cancel context.CancelFunc
	done   chan struct{} // closed when the tool has ended
}

// draft is groups that are not saved yet. They are in a file of their own, so
// everything that changes groups works on them too.
type draft struct {
	real   string // the file they are for
	base   string // its text when the draft was made
	folder string // of the draft's file
	undo   []step // of the real file
	before map[string]string
	// changes is how many entries it puts somewhere else.
	changes int
}

type (
	answerMsg struct {
		to     context.Context // the request it answers
		groups []core.List
		err    error
	}
	waitTick struct{ since time.Time }
)

// ai opens the dialog: for what is marked, or else for all without a group.
func (m *model) openAssist() {
	if m.draft == nil {
		m.assist.scope = m.assistScope()
		m.assist.wishes = nil
		if len(m.assist.scope) == 0 {
			m.say(true, m.whyNothing())
			return
		}
	}
	settings, err := ai.LoadSettings(ai.SettingsFile(m.groupsFile()))
	if err != nil {
		m.fail(err)
		return
	}
	m.assist.settings = settings
	tool, ok := settings.Chosen()
	if !ok {
		m.chooseTool()
		// Never another account without asking: it would get what this one may know.
		m.assist.lost = settings.Tool != ""
		return
	}
	m.askWhat(tool)
}

// askWhat asks what t is to do.
func (m *model) askWhat(t ai.Tool) {
	m.assist.tool, m.assist.allowed = t, m.assist.settings.Allows(m.Dir, t)
	m.mode, m.choice, m.name = asking, 0, m.assist.typed
}

// groupsFile is the real groups.toml, also while there is a draft.
func (m *model) groupsFile() string {
	if m.draft != nil {
		return m.draft.real
	}
	return m.File
}

// everything is all groups with all entries, whatever is hidden or searched for.
func (m *model) everything() []core.Group {
	o := m.Options
	o.Hidden, o.Folders = true, false
	groups, _ := o.grouped(m.Dir, m.entries, nil)
	return slices.DeleteFunc(groups, func(g core.Group) bool { return g.Source == core.FromPin })
}

// whyNothing is the text for when there is nothing to group.
func (m *model) whyNothing() string {
	told := func(e core.Entry) bool { return tellable(core.Item{Entry: e}) }
	switch {
	case len(m.marked) > 0:
		return "ai-only-hidden"
	case !slices.ContainsFunc(m.entries, told):
		return "ai-empty"
	}
	return "ai-nothing"
}

func (m *model) assistScope() []core.Entry {
	m.assist.keptOut = 0
	var keptOut []string
	if s := m.Config.Scope(m.Dir); s != nil {
		keptOut = s.Ungrouped
	}
	var out []core.Entry
	for _, g := range m.everything() {
		for _, i := range g.Items {
			wanted := m.marked[i.Name]
			if len(m.marked) == 0 {
				wanted = g.Source == core.FromNothing
				if wanted && tellable(i) && slices.Contains(keptOut, i.Name) {
					wanted = false
					m.assist.keptOut++
				}
			}
			if wanted && tellable(i) {
				out = append(out, i.Entry)
			}
		}
	}
	return out
}

// tellable: hidden entries, and names the file cannot hold, are never sent.
func tellable(i core.Item) bool {
	return i.Kind != core.Missing && !strings.HasPrefix(i.Name, ".") && strings.ToValidUTF8(i.Name, "") == i.Name
}

// places is the group of each entry; "" for none, as for a file under its type.
func (m *model) places() map[string]string {
	out := map[string]string{}
	for _, g := range m.everything() {
		for _, i := range g.Items {
			if g.Source.Grouped() {
				out[i.Name] = g.Name
			}
		}
	}
	return out
}

// changes is how many entries the draft puts somewhere else.
func (m *model) changes() int {
	now, n := m.places(), 0
	for _, e := range m.entries {
		if now[e.Name] != m.draft.before[e.Name] {
			n++
		}
	}
	return n
}

// --- the dialogs -----------------------------------------------------------------

func (m *model) chooseTool() {
	m.assist.tools, m.assist.lost = ai.Found(), false
	m.mode, m.choice = choosing, 0
	for i, t := range m.assist.tools {
		if t.Is(m.assist.tool) {
			m.choice = i
		}
	}
}

func (m *model) chooseKey(key string) {
	n := len(m.assist.tools) + 1 // the last is a command of one's own
	switch key {
	case "up", "shift+tab":
		m.choice = (m.choice + n - 1) % n
	case "down", "tab":
		m.choice = (m.choice + 1) % n
	case "esc":
		m.mode = browsing
	case "enter":
		if m.choice < n-1 {
			m.useTool(m.assist.tools[m.choice])
			return
		}
		m.mode, m.choice, m.name = commanding, 0, m.assist.settings.Command
	}
}

func (m *model) commandKey(msg tea.KeyMsg) {
	switch keyName(msg) {
	case "esc":
		m.chooseTool()
	case "enter":
		tool, err := ai.Own(m.name)
		if err == nil {
			err = tool.Check()
		}
		if err != nil {
			m.fail(err) // and stay, to correct it
			return
		}
		m.useTool(tool)
	default:
		m.name = typed(m.name, msg)
	}
}

func (m *model) useTool(t ai.Tool) {
	m.assist.settings.Choose(t)
	if !m.saveSettings() {
		return
	}
	m.askWhat(t)
}

func (m *model) saveSettings() bool {
	if err := m.assist.settings.Save(ai.SettingsFile(m.groupsFile())); err != nil {
		m.mode = browsing
		m.fail(err)
		return false
	}
	return true
}

// askChoice is one line of the dialog about the request, and what it does.
type askChoice struct {
	label string
	do    func(*model) tea.Cmd
}

func (m *model) askChoices() []askChoice {
	t := func(key string) string { return m.Text.Get(key) }
	send := askChoice{t("ai-start"), (*model).send}
	other := askChoice{t("ai-other-tool"), func(m *model) tea.Cmd { m.chooseTool(); return nil }}
	if m.draft == nil {
		out := []askChoice{send, other}
		if m.assist.allowed {
			out = append(out, askChoice{t("ai-forbid"), (*model).forbid})
		}
		return out
	}
	if strings.TrimSpace(m.name) != "" {
		send.label = t("ai-send")
		return []askChoice{send, other}
	}
	return []askChoice{
		{t("ai-apply"), func(m *model) tea.Cmd { m.apply(); return nil }},
		{t("ai-discard"), func(m *model) tea.Cmd { m.discard(); m.say(false, "ai-discarded"); return nil }},
	}
}

func (m *model) askKey(msg tea.KeyMsg) tea.Cmd {
	choices := m.askChoices()
	switch keyName(msg) {
	case "esc":
		m.mode, m.assist.typed = browsing, m.name
	case "up", "shift+tab":
		m.choice = (m.choice + len(choices) - 1) % len(choices)
	case "down", "tab":
		m.choice = (m.choice + 1) % len(choices)
	case "enter":
		m.assist.typed = m.name
		m.mode = browsing
		return choices[m.choice].do(m)
	default:
		if name := typed(m.name, msg); name != m.name {
			m.name, m.choice = name, 0
		}
	}
	return nil
}

func (m *model) forbid() tea.Cmd {
	m.assist.settings.Forbid(m.Dir, m.assist.tool)
	if m.saveSettings() {
		m.say(false, "ai-forbidden", "tool", m.assist.tool.Name)
	}
	return nil
}

func (m *model) allowKey(key string) tea.Cmd {
	switch key {
	case "left", "right", "up", "down", "pgup", "pgdown", "tab", "shift+tab":
		m.questionKey(key)
	case "esc":
		m.mode, m.choice = asking, 0
	case "enter":
		if m.choice == 1 {
			m.mode, m.choice = asking, 0
			return nil
		}
		m.assist.settings.Allow(m.Dir, m.assist.tool)
		if m.saveSettings() {
			m.assist.allowed = true
			return m.send()
		}
	}
	return nil
}

// --- the request -----------------------------------------------------------------

// send asks the tool, once the person has let it know about this folder.
func (m *model) send() tea.Cmd {
	a := &m.assist
	if !a.settings.Allows(m.Dir, a.tool) {
		m.ask(allowing, m.allowQuestion())
		return nil
	}
	wishes := a.wishes
	if wish := strings.TrimSpace(a.typed); wish != "" {
		wishes = append(slices.Clone(wishes), wish)
	}
	request := ai.Request{Dir: m.Dir, Items: a.scope, Now: map[string]string{}, Wishes: wishes, Language: m.Text.Language}
	now := m.places()
	for _, e := range a.scope {
		if g := now[e.Name]; g != "" {
			request.Now[e.Name] = m.Text.Group(g)
		}
	}
	for _, g := range m.everything() {
		if !g.Source.Grouped() {
			continue
		}
		list := core.List{Name: m.Text.Group(g.Name)}
		for _, i := range g.Items {
			if tellable(i) {
				list.Items = append(list.Items, i.Name)
			}
		}
		request.Groups = append(request.Groups, list)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	a.cancel, a.done, a.since = cancel, done, time.Now()
	m.mode = waiting
	tool, since := a.tool, a.since
	return tea.Batch(tickWait(since), func() tea.Msg {
		defer close(done)
		groups, err := ai.Ask(ctx, tool, request)
		return answerMsg{ctx, groups, err}
	})
}

func tickWait(since time.Time) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return waitTick{since} })
}

// stop ends a request that is running, and waits until its tool is gone.
func (m *model) stop() {
	if m.assist.cancel == nil {
		return
	}
	m.assist.cancel()
	select {
	case <-m.assist.done:
	case <-time.After(3 * time.Second):
	}
	m.assist.cancel = nil
}

// answered takes what the tool proposes. A cancelled request has no say.
func (m *model) answered(msg answerMsg) {
	if m.mode != waiting || msg.to.Err() != nil {
		return
	}
	a := &m.assist
	a.cancel()
	a.cancel = nil
	m.mode = browsing
	if msg.err != nil {
		m.fail(msg.err)
		return
	}
	fresh := m.draft == nil
	if fresh {
		if err := m.startDraft(); err != nil {
			m.fail(err)
			return
		}
	}
	if err := m.propose(msg.groups); err != nil {
		if fresh {
			m.discard()
		}
		m.fail(err)
		return
	}
	if wish := strings.TrimSpace(a.typed); wish != "" {
		a.wishes = append(a.wishes, wish)
	}
	a.typed = ""
	clear(m.marked)
	m.query = ""
	m.readGroups()
	m.arrange()
	if fresh {
		if m.draft.changes == 0 {
			m.discard()
			m.say(false, "ai-none", "tool", a.tool.Name)
			return
		}
		m.toChange()
	}
}

// toChange puts the cursor on the first entry that the draft moves.
func (m *model) toChange() {
	for i, r := range m.rows {
		if r.item >= 0 && m.isChanged(m.groups[r.group], m.groups[r.group].Items[r.item].Name) {
			m.list.Cursor = i
			m.list.Clamp()
			return
		}
	}
}

// isChanged reports whether the draft has put name in g.
func (m *model) isChanged(g core.Group, name string) bool {
	if m.draft == nil || g.Source == core.FromPin {
		return false
	}
	now := g.Name
	if !g.Source.Grouped() {
		now = ""
	}
	return m.draft.before[name] != now
}

// propose writes groups to the draft, as one step. Only entries that were asked
// about are moved; those the tool left out have no group.
func (m *model) propose(groups []core.List) error {
	to := map[string]string{}
	for _, g := range groups {
		if name, ok := text.GroupNamed(g.Name, m.Config); ok {
			for _, item := range g.Items {
				to[item] = name
			}
		}
	}
	var placings []core.Placing
	for _, e := range m.assist.scope {
		// The folder can have changed while the tool was at work.
		if _, err := os.Lstat(filepath.Join(m.Dir, e.Name)); err == nil {
			placings = append(placings, core.Placing{Name: e.Name, Group: to[e.Name]})
		}
	}
	return core.Arrange(m.store(), m.Dir, placings)
}

// --- the draft -------------------------------------------------------------------

func (m *model) startDraft() error {
	base, err := core.Store{File: m.File}.Text()
	if err != nil {
		return err
	}
	folder, err := os.MkdirTemp("", "lsgr-draft-")
	if err != nil {
		return core.Fail("interactive", "reason", err.Error())
	}
	file := filepath.Join(folder, "groups.toml")
	if err := os.WriteFile(file, []byte(base), 0o600); err != nil {
		os.RemoveAll(folder)
		return core.Fail("interactive", "reason", err.Error())
	}
	m.readGroups() // others may have changed them since
	m.draft = &draft{real: m.File, base: base, folder: folder, undo: m.undo, before: m.places()}
	m.File, m.undo = file, nil
	return nil
}

// discard goes back to the groups as they are saved.
func (m *model) discard() {
	if m.draft == nil {
		return
	}
	m.File, m.undo = m.draft.real, m.draft.undo
	os.RemoveAll(m.draft.folder)
	m.draft, m.assist.typed = nil, ""
	m.readGroups()
	m.arrange()
}

// apply saves the draft in one go. If the groups were changed elsewhere, both
// stay as they are.
func (m *model) apply() {
	text, err := core.Store{File: m.File}.Text()
	if err != nil {
		m.fail(err)
		return
	}
	d := m.draft
	if text != d.base {
		if err := (core.Store{File: d.real}).Replace(d.base, text); err != nil {
			m.fail(err)
			return
		}
	}
	m.discard()
	if text != d.base {
		m.record(d.base, text, false)
		m.done("ai-applied", "changes", m.count("ai-changes", d.changes))
	}
}

// --- how it looks ----------------------------------------------------------------

func (m *model) chooseBox() []string {
	w := m.boxWidth()
	labels := make([]string, 0, len(m.assist.tools)+1)
	for _, t := range m.assist.tools {
		labels = append(labels, preview.Clean(t.Name))
	}
	labels = append(labels, m.Text.Get("ai-own"))
	lines := []string{ui.Heading.Render(ui.Trunc(m.Text.Get("ai-choose-title"), w)), ""}
	if m.assist.lost {
		lines = append(lines, ansi.Wrap(m.Text.Get("ai-lost"), w, ""), "")
	}
	if len(m.assist.tools) == 0 {
		lines = append(lines, ansi.Wrap(m.Text.Get("ai-no-tools"), w, ""), "")
	}
	list := ui.List{Cursor: m.choice, N: len(labels), Height: max(min(len(labels), m.h-2-2*m.boxTop()-len(lines)), 1)}
	list.Clamp()
	start, end := list.Visible()
	for i := start; i < end; i++ {
		if i == m.choice {
			lines = append(lines, ui.Selected.Render(ui.Fit("▸ "+labels[i], w)))
		} else {
			lines = append(lines, ui.Fit("  "+labels[i], w))
		}
	}
	return m.box(lines)
}

func (m *model) commandBox() (box []string, row, column int) {
	return m.inputBox(m.Text.Get("ai-own"), m.Text.Get("ai-own-about"), m.Text.Get("ai-own-hint"), nil, 1)
}

func (m *model) askBox() (box []string, row, column int) {
	var labels []string
	for _, c := range m.askChoices() {
		labels = append(labels, c.label)
	}
	tool := preview.Clean(m.assist.tool.Name)
	about := m.count("ui-items", len(m.assist.scope))
	if m.assist.keptOut > 0 {
		about = m.Text.Get("ai-kept-out", "items", about, "count", strconv.Itoa(m.assist.keptOut))
	}
	hint := m.Text.Get("ai-wish-hint")
	if m.draft != nil {
		about = m.count("ai-changes", m.draft.changes)
		hint = m.Text.Get("ai-adjust-hint")
	}
	return m.inputBox(m.Text.Get("ai-title"), about+" · "+tool, hint, labels, 3)
}

func (m *model) allowQuestion() question {
	tool := preview.Clean(m.assist.tool.Name)
	body := m.Text.Get("ai-allow", "tool", tool)
	if !m.assist.tool.TextOnly {
		body += "\n\n" + m.Text.Get("ai-allow-open", "tool", tool)
	}
	body += "\n\n" + m.Text.Get("ai-allow-once", "file", core.Short(ai.SettingsFile(m.groupsFile())))
	title := m.Text.Get("ai-allow-title", "tool", tool, "path", preview.Clean(ai.Folder(m.Dir)))
	return question{title, body, m.Text.Get("ai-allow-yes"), m.Text.Get("ai-allow-no")}
}

func (m *model) waitBox() []string {
	w := m.boxWidth()
	seconds := strconv.Itoa(int(time.Since(m.assist.since).Seconds()))
	return m.box([]string{
		ui.Heading.Render(ui.Fit(m.Text.Get("ai-waiting", "tool", preview.Clean(m.assist.tool.Name)), w)),
		"",
		ui.Faint.Render(ui.Fit(m.Text.Get("ai-seconds", "count", seconds), w)),
	})
}
