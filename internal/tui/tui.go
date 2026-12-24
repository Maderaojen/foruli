// Package tui is the interactive view: `lsgr -i`.
package tui

import (
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Maderaojen/specula/locale"
	"github.com/Maderaojen/specula/preview"
	"github.com/Maderaojen/specula/ui"
	"github.com/Maderaojen/specula/view"

	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

// Options is how the view starts.
type Options struct {
	Dir     string // as core.Real gives it
	File    string // groups.toml
	Config  *core.Config
	Text    *text.Text
	Hidden  bool
	Folders bool // leave files out

	// SetupFile is what Setup would add a line to, so that Enter can take the
	// shell to a folder; "" when there is nothing to offer.
	SetupFile string
	Setup     func() error

	Assist bool // start with the dialog for grouping with AI
}

// Run shows the view until the person leaves. It returns the folder to go to,
// or "" to stay.
func Run(o Options) (string, error) {
	locale.Use(locale.Lang(o.Text.Language))
	m, err := newModel(o)
	if err != nil {
		return "", err
	}
	if o.Assist {
		m.openAssist()
	}
	defer m.discard()
	defer m.stop()
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithOutput(output{os.Stdout, m.caret}))
	// Bubble Tea leaves on SIGTERM, but a closed terminal would end the program at
	// once, and an AI tool it started would go on alone.
	closed := make(chan os.Signal, 1)
	signal.Notify(closed, syscall.SIGHUP)
	defer signal.Stop(closed)
	go func() {
		<-closed
		p.Quit()
	}()
	if _, err := p.Run(); err != nil {
		return "", core.Fail("interactive", "reason", err.Error())
	}
	return m.goTo, nil
}

type mode int

const (
	browsing mode = iota // typing narrows the list
	placing              // typing picks the group for the chosen entries
	managing             // a group: typing changes its name
	helping              // showing every key
	offering             // asking whether to set up going to a folder

	// See assist.
	choosing   // an AI tool
	commanding // typing one's own command for it
	asking     // typing what is wanted, or what to do with the draft
	allowing   // whether the tool may know about the folder
	waiting    // for its answer
)

// layout is where the preview is.
type layout int

const (
	beside layout = iota
	below
	off
)

// row is one line of the list: a heading, or an item under it.
type row struct {
	group int // index into groups
	item  int // index into its items, or heading, or divider
}

const (
	heading = -1
	divider = -2 // the line below the pins; the cursor steps over it
)

type model struct {
	Options
	entries []core.Entry
	groups  []core.Group
	folded  map[string]bool   // groups shown as only their heading
	entered map[string]string // the group in which each folder was gone into
	marked  map[string]bool
	rows    []row
	// What drawing needs of the disk is read before, or every key would wait for
	// a slow one.
	path    string         // Dir as people write it
	scope   *core.Scope    // the groups made in Dir, or nil
	counted map[string]int // folders in each folded one
	list    ui.List
	w, h    int

	mode      mode
	query     string // what narrows the list
	name      string // typed while placing
	choice    int    // the line or button that is chosen in a dialog
	scroll    int    // the first line shown of a dialog that is too long
	question  question
	lastGroup string
	managed   string // the group that managing is about
	undo      []step

	assist assist
	draft  *draft // or nil

	layout  layout
	preview previewState
	pager   *view.Model // a file shown over the whole screen

	flash string
	bad   bool // flash is about a failure
	goTo  string

	caret *atomic.Value // see output
}

// step is one change of the file. A quiet one, such as closing the pins, is
// taken back along with the one before it.
type step struct {
	Before string `json:"before"`
	After  string `json:"after"`
	Dir    string `json:"dir"` // where it was made
	Quiet  bool   `json:"quiet,omitempty"`
}

func (m *model) store() core.Store { return m.storeAs(false) }

// storeAs: a quiet change is no step of its own.
func (m *model) storeAs(quiet bool) core.Store {
	return core.Store{File: m.File, Changed: func(before, after string) { m.record(before, after, quiet) }}
}

func newModel(o Options) (*model, error) {
	m := &model{Options: o, folded: map[string]bool{}, entered: map[string]string{}, marked: map[string]bool{}, w: 80, h: 24, caret: &atomic.Value{}}
	if err := m.load(); err != nil {
		return nil, err
	}
	m.first()
	m.recall()
	return m, nil
}

func (m *model) Init() tea.Cmd { return nil }

// --- the list ------------------------------------------------------------------

// load reads the folder again.
func (m *model) load() error {
	entries, err := core.Scan(m.Dir, true)
	if err != nil {
		return err
	}
	m.entries = entries
	m.path, m.counted = core.Short(m.Dir), map[string]int{}
	m.arrange()
	return nil
}

// arrange puts the entries in groups and makes the rows, keeping the cursor on
// the same entry when it is still there.
func (m *model) arrange() {
	name, group := m.current()
	var closed bool
	o := m.Options
	o.Hidden = o.Hidden || slices.ContainsFunc(m.terms(), func(p string) bool { return strings.HasPrefix(p, ".") })
	m.groups, closed = o.grouped(m.Dir, m.entries, m.marked)
	m.folded[core.Pinned] = closed
	if m.query != "" && len(m.groups) > 0 && m.groups[0].Source == core.FromPin {
		m.groups = m.groups[1:] // what is found is shown once, in its group
	}
	m.rows = nil
	for g, one := range m.groups {
		var items []row
		for i, item := range one.Items {
			if m.matches(one, item) {
				items = append(items, row{g, i})
			}
		}
		if len(items) == 0 {
			continue
		}
		m.rows = append(m.rows, row{g, heading})
		// A search shows what it finds, also in closed groups.
		if !m.folded[one.Name] || m.query != "" {
			m.rows = append(m.rows, items...)
		}
		if one.Source == core.FromPin {
			m.rows = append(m.rows, row{g, divider})
		}
	}
	m.list.N = len(m.rows)
	m.point(name, group)

	m.scope = m.Config.Scope(m.Dir)
	if m.draft != nil {
		m.draft.changes = m.changes()
	}
	for _, g := range m.groups {
		for _, i := range g.Items {
			for _, f := range i.Folded {
				if _, ok := m.counted[f.Name]; !ok {
					m.counted[f.Name] = core.CountFolders(filepath.Join(m.Dir, f.Name))
				}
			}
		}
	}
}

// terms is what is searched for: with | (or the ｜ of a Chinese keyboard) any of
// several will do.
func (m *model) terms() []string {
	var out []string
	for _, t := range strings.FieldsFunc(strings.ToLower(m.query), func(r rune) bool { return r == '|' || r == '｜' }) {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// matches: a term is part of the name of the entry or of its group. A dot alone
// is for hidden entries; nearly every file has one somewhere.
func (m *model) matches(g core.Group, i core.Item) bool {
	name, label := strings.ToLower(i.Name), strings.ToLower(m.label(g))
	terms := m.terms()
	return len(terms) == 0 || slices.ContainsFunc(terms, func(t string) bool {
		if t == "." {
			return strings.HasPrefix(name, ".")
		}
		return strings.Contains(name, t) || strings.Contains(label, t)
	})
}

func (o Options) label(g core.Group) string { return o.Text.Label(g, o.Config) }

// current is the entry under the cursor ("" on a heading) and its group.
func (m *model) current() (name, group string) {
	if m.list.Cursor < 0 || m.list.Cursor >= len(m.rows) {
		return "", ""
	}
	r := m.rows[m.list.Cursor]
	group = m.groups[r.group].Name
	if r.item >= 0 {
		name = m.groups[r.group].Items[r.item].Name
	}
	return name, group
}

func (m *model) item() *core.Item {
	if len(m.rows) == 0 || m.rows[m.list.Cursor].item < 0 {
		return nil
	}
	r := m.rows[m.list.Cursor]
	return &m.groups[r.group].Items[r.item]
}

// point moves the cursor to an entry, in group if it is there, or else to the
// heading of group, or else leaves it where it is.
func (m *model) point(name, group string) {
	at, top := -1, -1
	for i, r := range m.rows {
		g := m.groups[r.group]
		if r.item < 0 {
			if g.Name == group && r.item == heading {
				top = i
			}
			continue
		}
		if name != "" && g.Items[r.item].Name == name && (at < 0 || g.Name == group) {
			at = i
		}
	}
	switch {
	case at >= 0:
		m.list.Cursor = at
	case top >= 0 && name == "":
		m.list.Cursor = top
	}
	m.move("")
}

// move moves the cursor by a key, stepping over the divider.
func (m *model) move(key string) {
	m.list.Move(key)
	m.list.Clamp()
	if len(m.rows) > 0 && m.rows[m.list.Cursor].item == divider {
		if key == "up" || key == "pgup" {
			m.list.Cursor--
		} else {
			m.list.Cursor++
		}
		m.list.Clamp()
	}
}

// first puts the cursor on the first entry: a heading has nothing to preview.
func (m *model) first() {
	m.list.Cursor = 0
	if i := slices.IndexFunc(m.rows, func(r row) bool { return r.item >= 0 }); i >= 0 {
		m.list.Cursor = i
	}
	m.list.Clamp()
}

// found is how many entries of g the search leaves.
func (m *model) found(g core.Group) int {
	n := 0
	for _, i := range g.Items {
		if m.matches(g, i) {
			n++
		}
	}
	return n
}

func (m *model) counts() (groups, items int) {
	for _, g := range m.groups {
		if n := m.found(g); n > 0 && g.Source != core.FromPin {
			groups++
			items += n
		}
	}
	return groups, items
}

// --- keys ----------------------------------------------------------------------

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.w, m.h = size.Width, size.Height
		m.careful()
	}
	if m.pager != nil {
		switch msg := msg.(type) {
		case view.CloseMsg:
			m.pager = nil
			return m, m.refresh()
		case view.PictureReadyMsg: // what it needs was just installed
			m.pager = nil
			return m, m.open(filepath.Base(msg.Path))
		case previewMsg, previewTick:
		default:
			_, cmd := m.pager.Update(msg)
			return m, cmd
		}
	}
	switch msg := msg.(type) {
	case previewTick:
		return m, m.render(msg)
	case previewMsg:
		m.preview.done(msg)
		return m, nil
	case view.GalleryDoneMsg:
		if msg.Err != nil {
			m.say(true, "ui-open-failed", "reason", msg.Err.Error())
		}
		m.point(filepath.Base(msg.Path), "")
	case waitTick:
		if m.mode == waiting && msg.since.Equal(m.assist.since) {
			return m, tickWait(msg.since)
		}
		return m, nil
	case answerMsg:
		m.flash = ""
		m.answered(msg)
	case tea.KeyMsg:
		m.flash = ""
		cmd := m.key(msg)
		m.layoutList()
		return m, tea.Batch(cmd, m.refresh())
	}
	m.layoutList()
	return m, m.refresh()
}

func (m *model) say(bad bool, key string, pairs ...string) {
	m.flash, m.bad = m.Text.Get(key, pairs...), bad
}

func (m *model) fail(err error) {
	m.flash, m.bad = strings.SplitN(m.Text.Error(err), "\n", 2)[0], true
}

func (m *model) key(msg tea.KeyMsg) tea.Cmd {
	if keyName(msg) == "ctrl+c" {
		return tea.Quit
	}
	switch m.mode {
	case placing:
		return m.placeKey(msg)
	case offering:
		return m.offerKey(msg)
	case managing:
		return m.manageKey(msg)
	case choosing:
		m.chooseKey(keyName(msg))
		return nil
	case commanding:
		m.commandKey(msg)
		return nil
	case asking:
		return m.askKey(msg)
	case allowing:
		return m.allowKey(keyName(msg))
	case waiting:
		if keyName(msg) == "esc" {
			m.stop()
			m.mode, m.choice = asking, 0
		}
		return nil
	case helping:
		switch key := keyName(msg); key {
		case "up", "down":
			m.scroll = max(m.scroll+map[string]int{"up": -1, "down": 1}[key], 0)
		default:
			m.mode = browsing
		}
		return nil
	}
	switch key := keyName(msg); key {
	case "esc": // one step at a time
		switch {
		case m.query != "":
			m.search("")
		case len(m.marked) > 0:
			clear(m.marked)
			m.arrange()
		case m.draft != nil: // leaving is a decision
			m.openAssist()
		default:
			return tea.Quit
		}
	case "enter":
		if len(m.marked) > 0 { // entries are marked to do something with them
			m.mode, m.choice, m.name = placing, 0, ""
			return nil
		}
		return m.enter()
	case "right":
		return m.right()
	case "left":
		m.left()
	case "up", "down", "pgup", "pgdown", "home", "end":
		m.move(key)
	case " ": // a search has no use for it
		m.mark()
	case "ctrl+a":
		m.markAll(m.shown())
	case "shift+up", "shift+down":
		if len(m.chosen()) == 0 && len(m.rows) > 0 {
			m.moveGroup(key == "shift+up")
			return nil
		}
		m.pin(key == "shift+up")
	case "ctrl+z":
		m.takeBack()
	case "?", "？":
		m.mode, m.scroll = helping, 0
	case "*", "＊":
		m.openAssist()
	case "tab":
		m.layout = (m.layout + 1) % 3
	case "ctrl+r":
		m.reload()
	default:
		if q := typed(m.query, msg); q != m.query {
			m.search(q)
		}
	}
	return nil
}

// search narrows the list to query. Cleared, it leaves the cursor on the entry
// that was found.
func (m *model) search(query string) {
	nothing := len(m.rows) == 0
	m.query = query
	m.arrange()
	if query != "" || nothing {
		m.first()
	}
}

// reload reads the folder and the groups again. What is gone cannot stay marked.
func (m *model) reload() {
	m.readGroups()
	if err := m.load(); err != nil {
		m.fail(err)
		return
	}
	there := map[string]bool{}
	for _, g := range m.groups {
		for _, i := range g.Items {
			there[i.Name] = true
		}
	}
	maps.DeleteFunc(m.marked, func(name string, _ bool) bool { return !there[name] })
}

func (m *model) placeKey(msg tea.KeyMsg) tea.Cmd {
	choices := m.choices(m.name)
	switch keyName(msg) {
	case "esc":
		m.mode = browsing
	case "enter":
		if len(choices) > 0 {
			m.mode = browsing
			if to := choices[m.choice]; to.none {
				m.takeOut()
			} else {
				m.place(to.name)
			}
		}
	case "down", "tab":
		m.choice = (m.choice + 1) % max(len(choices), 1)
	case "up", "shift+tab":
		m.choice = (m.choice + len(choices) - 1) % max(len(choices), 1)
	default:
		if name := typed(m.name, msg); name != m.name {
			m.name, m.choice = name, 0
		}
	}
	return nil
}

// enter: a folder is where to go, a file opens, a heading opens and closes.
func (m *model) enter() tea.Cmd {
	item := m.item()
	if item == nil {
		if len(m.rows) == 0 {
			return nil
		}
		if g := m.groups[m.rows[m.list.Cursor].group]; own(g) || g.Source == core.FromPrefix {
			m.mode, m.choice, m.managed = managing, 0, g.Name
			m.name = m.label(g)
		} else {
			m.fold(!m.folded[g.Name])
		}
		return nil
	}
	if item.Kind == core.Folder {
		if m.stay() {
			return nil
		}
		if m.SetupFile != "" && !m.notNow() {
			m.ask(offering, question{m.Text.Get("ui-setup-title"), m.Text.Get("ui-setup", "file", m.SetupFile), m.Text.Get("ui-setup-yes"), m.Text.Get("ui-setup-no")})
			return nil
		}
		return m.leaveTo(*item)
	}
	return m.open(item.Name)
}

// stay says so when a draft has to be decided on before going elsewhere.
func (m *model) stay() bool {
	if m.draft != nil {
		m.say(true, "ai-decide-first")
	}
	return m.draft != nil
}

func (m *model) leaveTo(item core.Item) tea.Cmd {
	m.goTo = filepath.Join(m.Dir, item.Name)
	return tea.Quit
}

// ask opens a dialog with a yes and a no.
func (m *model) ask(which mode, q question) {
	m.mode, m.question, m.choice, m.scroll = which, q, 0, 0
	m.careful()
}

// careful chooses no when not all of a question is in sight: Enter then never
// agrees to something unread.
func (m *model) careful() {
	if m.scrolls() {
		m.choice = 1
	}
}

// questionKey moves in a question.
func (m *model) questionKey(key string) {
	step := map[string]int{"up": -1, "down": 1, "pgup": -5, "pgdown": 5}[key]
	switch {
	case step != 0 && m.scrolls():
		m.scroll = max(m.scroll+step, 0)
	case key != "pgup" && key != "pgdown":
		m.choice = 1 - m.choice
	}
}

// offerKey: yes sets up and goes, no only goes this once, Esc stays here.
// m.choice is the button that Enter presses: 0 yes, 1 no.
func (m *model) offerKey(msg tea.KeyMsg) tea.Cmd {
	key := keyName(msg)
	if key == "enter" {
		key = [...]string{"y", "n"}[m.choice]
	}
	switch key {
	case "left", "right", "up", "down", "pgup", "pgdown", "tab", "shift+tab", "h", "l":
		m.questionKey(key)
	case "y":
		m.mode = browsing
		if err := m.Setup(); err != nil {
			m.fail(err)
			return nil
		}
		return m.leaveTo(*m.item())
	case "n":
		m.rememberNotNow()
		return m.leaveTo(*m.item())
	case "esc", "q":
		m.mode = browsing
	}
	return nil
}

func (m *model) right() tea.Cmd {
	item := m.item()
	if item == nil {
		if len(m.rows) > 0 {
			m.fold(false)
		}
		return nil
	}
	if item.Kind == core.Folder {
		path := filepath.Join(m.Dir, item.Name)
		_, m.entered[core.Real(path)] = m.current()
		m.visit(path, "")
		return nil
	}
	return m.open(item.Name)
}

// left closes an open group from its heading; anywhere else it goes up.
func (m *model) left() {
	if len(m.rows) > 0 && m.item() == nil {
		if _, group := m.current(); !m.folded[group] && m.query == "" {
			m.fold(true)
			return
		}
	}
	m.up()
}

func (m *model) up() {
	if parent := filepath.Dir(m.Dir); parent != m.Dir {
		m.visit(parent, filepath.Base(m.Dir))
	}
}

// visit shows another folder, with the cursor on name.
func (m *model) visit(dir, name string) {
	if m.stay() {
		return
	}
	from, query := m.Dir, m.query
	m.Dir, m.query = core.Real(dir), ""
	if err := m.load(); err != nil {
		m.Dir, m.query = from, query
		m.fail(err)
		return
	}
	m.marked, m.folded = map[string]bool{}, map[string]bool{}
	m.arrange()
	m.first()
	m.point(name, m.entered[from])
}

func (m *model) fold(closed bool) {
	_, group := m.current()
	if group == core.Pinned { // remembered for the next time
		if err := m.storeAs(true).ClosePins(m.Dir, closed); err != nil {
			m.fail(err)
			return
		}
		m.readGroups()
	}
	m.folded[group] = closed
	m.arrange()
}

// mark marks the entry under the cursor, or on a heading its whole group; again
// takes the marks away.
func (m *model) mark() {
	m.markAll(m.markable())
	if m.item() == nil {
		return
	}
	// On to the next entry, past headings: Space there takes a whole group.
	rest := m.rows[m.list.Cursor+1:]
	if i := slices.IndexFunc(rest, func(r row) bool { return r.item >= 0 }); i >= 0 {
		m.list.Cursor += i + 1
		m.list.Clamp()
	}
}

// markable is what Space acts on.
func (m *model) markable() []string {
	if len(m.rows) == 0 {
		return nil
	}
	if item := m.item(); item != nil {
		return []string{item.Name}
	}
	g := m.groups[m.rows[m.list.Cursor].group]
	var names []string
	for _, i := range g.Items {
		if m.matches(g, i) {
			names = append(names, i.Name)
		}
	}
	return names
}

// allMarked: marking names again takes their marks away.
func (m *model) allMarked(names []string) bool {
	return !slices.ContainsFunc(names, func(n string) bool { return !m.marked[n] })
}

// shown is the entries on the list now: not those in closed groups.
func (m *model) shown() []string {
	var names []string
	for _, r := range m.rows {
		if r.item >= 0 {
			names = append(names, m.groups[r.group].Items[r.item].Name)
		}
	}
	return names
}

// markAll marks names, or takes their marks away when all of them have one.
func (m *model) markAll(names []string) {
	on := !m.allMarked(names)
	for _, n := range names {
		if on {
			m.marked[n] = true
		} else {
			delete(m.marked, n)
		}
	}
}

func (m *model) open(name string) tea.Cmd {
	path := filepath.Join(m.Dir, name)
	f, err := preview.Stat(path)
	if err != nil {
		m.say(true, "ui-open-failed", "reason", err.Error())
		return nil
	}
	options := view.Options{App: "lsgr"}
	if preview.IsImage(f) && len(preview.MissingDeps(preview.Find(f).Deps())) == 0 {
		// The other files on the list are reached with ← →.
		var paths []string
		at := 0
		for _, r := range m.rows {
			if r.item < 0 || m.groups[r.group].Items[r.item].Kind != core.File {
				continue
			}
			p := filepath.Join(m.Dir, m.groups[r.group].Items[r.item].Name)
			if p == path {
				at = len(paths)
			}
			paths = append(paths, p)
		}
		return view.NewGallery(paths, at, options).Cmd()
	}
	pager, cmd := view.Open(path, options, m.w, m.h)
	m.pager = pager
	return cmd
}
