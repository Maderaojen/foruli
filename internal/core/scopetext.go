package core

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/creachadair/tomledit"
	"github.com/creachadair/tomledit/parser"
)

var errShape = errors.New("unexpected shape")

// scopeText is the lines of the file, and where one folder's lists are in them.
type scopeText struct {
	lines  []string
	lists  []*listText
	pins   *listText // or nil
	closed *listText // pinned_closed, or nil
	path   string    // of a scope that has to be made, or ""
	main   int       // the last line of [[scopes]] itself
	groups int       // the last line of [scopes.groups], or 0
}

// listText is one list: group is "" for ungrouped. New lists have no lines yet.
type listText struct {
	group       string
	kv          *parser.KeyValue
	first, last int // lines, from 1; 0 for a new list
	changed     bool
	gone        bool // to be removed
}

func newList(name string) *listText {
	return &listText{kv: &parser.KeyValue{Name: parser.Key{name}, Value: parser.Value{X: parser.Array{}}}}
}

func (l *listText) empty() bool {
	values, ok := l.kv.Value.X.(parser.Array)
	return ok && !slices.ContainsFunc(values, func(i parser.ArrayItem) bool { _, ok := i.(parser.Value); return ok })
}

func (l *listText) has(item string) bool {
	values, _ := l.kv.Value.X.(parser.Array)
	return slices.ContainsFunc(values, func(i parser.ArrayItem) bool {
		v, ok := i.(parser.Value)
		if !ok {
			return false
		}
		name, ok := content(v)
		return ok && name == item
	})
}

func (l *listText) remove(items []string) error {
	values, ok := l.kv.Value.X.(parser.Array)
	if !ok {
		return errShape
	}
	kept := slices.DeleteFunc(slices.Clone(values), func(item parser.ArrayItem) bool {
		v, ok := item.(parser.Value)
		if !ok {
			return false // a comment
		}
		name, ok := content(v)
		return ok && slices.Contains(items, name)
	})
	if len(kept) < len(values) {
		l.kv.Value.X, l.changed = kept, true
	}
	return nil
}

func (l *listText) add(items []string) error {
	values, ok := l.kv.Value.X.(parser.Array)
	if !ok {
		return errShape
	}
	for _, item := range items {
		if !l.has(item) {
			values = append(values, quoted(item))
			l.kv.Value.X = values
		}
	}
	l.changed = true
	return nil
}

func readScope(text, dir string) (*scopeText, error) {
	doc, err := tomledit.Parse(strings.NewReader(text))
	if err != nil {
		return nil, err
	}
	t := &scopeText{lines: strings.Split(strings.TrimRight(text, "\n"), "\n")}
	if doc.Global != nil {
		for _, item := range doc.Global.Items {
			if kv, ok := item.(*parser.KeyValue); ok && kv.Name[0] == "scopes" {
				return nil, errShape // scopes = [...]
			}
		}
	}
	isScope := func(s *tomledit.Section) bool { return s.TableName().Equals(parser.Key{"scopes"}) }
	paths := make([]string, len(doc.Sections))
	for i, section := range doc.Sections {
		for _, item := range section.Items {
			if kv, ok := item.(*parser.KeyValue); ok && isScope(section) && kv.Name.Equals(parser.Key{"path"}) {
				paths[i], _ = content(kv.Value)
			}
		}
	}
	at := folderAt(paths, dir)
	if at < 0 {
		t.path = Short(dir)
		return t, nil
	}
	for i, section := range doc.Sections[at:] {
		if i > 0 && isScope(section) {
			break
		}
		inGroups := section.TableName().Equals(parser.Key{"scopes", "groups"})
		if i > 0 && !inGroups {
			continue
		}
		end := section.Line
		for _, item := range section.Items {
			kv, ok := item.(*parser.KeyValue)
			if !ok {
				continue
			}
			list := &listText{kv: kv, first: kv.Line, last: t.valueEnd(kv.Line)}
			end = list.last
			switch {
			case inGroups && len(kv.Name) == 1:
				list.group = kv.Name[0]
			case !inGroups && kv.Name.Equals(parser.Key{"pinned"}):
				t.pins = list
				continue
			case !inGroups && kv.Name.Equals(parser.Key{"pinned_closed"}):
				t.closed = list
				continue
			case !inGroups && kv.Name.Equals(parser.Key{Ungrouped}):
			case !inGroups && kv.Name[0] == "groups" && len(kv.Name) == 2:
				list.group = kv.Name[1]
			case !inGroups && kv.Name[0] == "groups":
				return nil, errShape // groups = {...}
			default:
				continue
			}
			t.lists = append(t.lists, list)
		}
		if inGroups {
			t.groups = end
		} else {
			t.main = end
		}
	}
	return t, nil
}

// valueEnd is the last line of the value that starts on line first: the one
// where every bracket is closed, not counting those in strings and comments.
func (t *scopeText) valueEnd(first int) int {
	depth := 0
	for n := first; n <= len(t.lines); n++ {
		line := t.lines[n-1]
		var quote byte
		for i := 0; i < len(line); i++ {
			c := line[i]
			switch {
			case quote != 0:
				if c == '\\' && quote == '"' {
					i++
				} else if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '#':
				i = len(line)
			case c == '[' || c == '{':
				depth++
			case c == ']' || c == '}':
				depth--
			}
		}
		if depth <= 0 {
			return n
		}
	}
	return len(t.lines)
}

// takeOut removes items from every group; a list this empties goes too.
func (t *scopeText) takeOut(items []string) error {
	for _, list := range t.lists {
		if err := list.remove(items); err != nil {
			return err
		}
	}
	return nil
}

// put adds those of items that are not there yet to the list of group.
func (t *scopeText) put(group string, items []string) error {
	if len(items) == 0 {
		return nil
	}
	at := slices.IndexFunc(t.lists, func(l *listText) bool { return l.group == group })
	if at < 0 {
		list := newList(cmp.Or(group, Ungrouped))
		list.group = group
		t.lists = append(t.lists, list)
		at = len(t.lists) - 1
	}
	return t.lists[at].add(items)
}

func (t *scopeText) rename(from, to string) {
	if at := slices.IndexFunc(t.lists, func(l *listText) bool { return l.group == from }); at >= 0 {
		l := t.lists[at]
		l.kv.Name = append(slices.Clone(l.kv.Name[:len(l.kv.Name)-1]), to)
		l.group, l.changed = to, true
	}
}

func (t *scopeText) pin(items []string, on bool) error {
	if t.pins == nil {
		t.pins = newList("pinned")
	}
	if err := t.pins.remove(items); err != nil {
		return err
	}
	if on {
		return t.pins.add(items)
	}
	if t.pins.empty() && t.closed != nil {
		t.closed.changed, t.closed.gone = true, true // new pins start open
	}
	return nil
}

func (t *scopeText) closePins(closed bool) {
	if t.closed == nil {
		if !closed {
			return
		}
		t.closed = newList("pinned_closed")
	}
	t.closed.kv.Value.X = parser.MustValue(strconv.FormatBool(closed)).X
	t.closed.changed, t.closed.gone = true, !closed
}

// move puts the lines of one group, with the comment right above them, next to
// those of another.
func (t *scopeText) move(name, other string, after bool) error {
	span := func(group string) (from, to int, inTable, ok bool) { // lines[from:to]
		at := slices.IndexFunc(t.lists, func(l *listText) bool { return l.group == group })
		if at < 0 {
			return 0, 0, false, false
		}
		l := t.lists[at]
		from = l.first - 1
		for from > 0 && strings.HasPrefix(strings.TrimSpace(t.lines[from-1]), "#") {
			from--
		}
		return from, l.last, len(l.kv.Name) == 1, true
	}
	a1, a2, aTable, okA := span(name)
	b1, b2, bTable, okB := span(other)
	if !okA || !okB || aTable != bTable {
		return errShape
	}
	at := b1
	if after {
		at = b2
	}
	moved := slices.Clone(t.lines[a1:a2])
	if at >= a2 {
		at -= a2 - a1
	}
	t.lines = slices.Insert(slices.Delete(slices.Clone(t.lines), a1, a2), at, moved...)
	return nil
}

// written is the whole file with the changed lists.
func (t *scopeText) written() string {
	// after[n] is what goes below line n; instead[n] replaces it.
	after, instead := map[int][]string{}, map[int][]string{}
	end := len(t.lines)
	var top, groups []string // new lists of the scope, and of its groups
	for _, list := range slices.Concat([]*listText{t.pins, t.closed}, t.lists) {
		if list == nil || !list.changed {
			continue
		}
		var text []string
		if !list.gone && !list.empty() {
			text = lineText(list.kv)
		}
		switch {
		case list.first > 0:
			for n := list.first; n <= list.last; n++ {
				instead[n] = nil
			}
			instead[list.first] = text
		case list.group == "":
			top = append(top, text...)
		default:
			groups = append(groups, text...)
		}
	}
	if len(groups) > 0 && t.groups == 0 {
		groups = append([]string{"", "[scopes.groups]"}, groups...)
	}
	switch {
	case t.path != "":
		path := lineText(&parser.KeyValue{Name: parser.Key{"path"}, Value: quoted(t.path)})
		after[end] = slices.Concat([]string{"", "[[scopes]]"}, path, top, groups)
	case t.groups == 0:
		after[t.main] = append(top, groups...)
	default:
		after[t.main] = top
		after[t.groups] = append(after[t.groups], groups...)
	}
	var out []string
	for i, line := range t.lines {
		if text, ok := instead[i+1]; ok {
			out = append(out, text...)
		} else {
			out = append(out, line)
		}
		out = append(out, after[i+1]...)
	}
	return strings.Join(out, "\n") + "\n"
}

// lineText is a setting as lines, without the comment above it: that one is
// still in the file.
func lineText(kv *parser.KeyValue) []string {
	bare := *kv
	bare.Block = nil
	var b bytes.Buffer
	doc := &tomledit.Document{Global: &tomledit.Section{Items: []parser.Item{&bare}}}
	if err := (tomledit.Formatter{}).Format(&b, doc); err != nil {
		return []string{bare.String()}
	}
	return strings.Split(strings.Trim(b.String(), "\n"), "\n")
}

// quoted is text as a TOML string.
func quoted(s string) parser.Value {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return parser.MustValue(b.String())
}

// content is what a TOML string says.
func content(v parser.Value) (string, bool) {
	c, err := parseText(v.X.String())
	return c, err == nil
}
