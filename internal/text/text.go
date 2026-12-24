// Package text looks up what a person reads in locales/.
package text

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
	"github.com/jeandeaual/go-locale"

	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/locales"
)

// Languages there are texts for. The first is used when none fits.
var Languages = []string{"en", "zh-TW"}

// Text is every text in one language.
type Text struct {
	Language string
	words    map[string]string
}

// New picks the language: LSGR_LANG, then the configured one, then the system's.
func New(configured string) *Text {
	for _, wanted := range []string{os.Getenv("LSGR_LANG"), configured} {
		if wanted != "" {
			return Of(pick(wanted))
		}
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {
			return Of(pick(v))
		}
	}
	system, _ := locale.GetLocale()
	return Of(pick(system))
}

func pick(wanted string) string {
	wanted = strings.ToLower(strings.ReplaceAll(wanted, "_", "-"))
	for _, traditional := range []string{"zh-tw", "zh-hk", "zh-mo", "zh-hant"} {
		if strings.HasPrefix(wanted, traditional) {
			return "zh-TW"
		}
	}
	return Languages[0]
}

// Of is the texts of one of Languages.
func Of(language string) *Text { return loaded[language]() }

// loaded reads each language once. Nothing may change what it gives.
var loaded = func() map[string]func() *Text {
	all := map[string]func() *Text{}
	for _, l := range Languages {
		all[l] = sync.OnceValue(func() *Text { return load(l) })
	}
	return all
}()

func load(language string) *Text {
	file, err := locales.Files.ReadFile(language + ".toml")
	if err != nil {
		panic(err) // built in, and checked by a test
	}
	var sections struct {
		Plain map[string]string `toml:"text"`
		Error map[string]string `toml:"error"`
	}
	if err := toml.Unmarshal(file, &sections); err != nil {
		panic(err)
	}
	words := sections.Plain
	for code, s := range sections.Error {
		words["error."+code] = s
	}
	return &Text{language, words}
}

// Get is a text, with {name} replaced from pairs of name and value.
func (t *Text) Get(key string, pairs ...string) string {
	args := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		args[pairs[i]] = pairs[i+1]
	}
	return fill(t.words[key], args)
}

// Error is what to tell a person about err.
func (t *Text) Error(err error) string {
	if e, ok := err.(*core.Error); ok {
		if s, ok := t.words["error."+e.Code]; ok {
			return fill(s, e.Args)
		}
	}
	return err.Error()
}

// fill replaces each {name} once, so a value that holds braces is safe.
func fill(s string, args map[string]string) string {
	var b strings.Builder
	for {
		before, after, ok := strings.Cut(s, "{")
		b.WriteString(before)
		if !ok {
			return b.String()
		}
		name, rest, _ := strings.Cut(after, "}")
		b.WriteString(args[name])
		s = rest
	}
}

func builtIns() []string {
	ids := []string{core.OtherFiles, core.Ungrouped}
	for _, t := range core.BuiltInTypes {
		ids = append(ids, t.Name)
	}
	return ids
}

// Group is the name shown for a group: built-in ones are translated.
func (t *Text) Group(name string) string {
	if slices.Contains(builtIns(), name) {
		return t.words[name]
	}
	return name
}

// Label is the name shown for g, which a person can set for those without a group.
func (t *Text) Label(g core.Group, c *core.Config) string {
	switch {
	case g.Source == core.FromPin:
		return t.Get("pinned")
	case g.Name == core.Ungrouped && c.Rules.UngroupedLabel != "":
		return c.Rules.UngroupedLabel
	}
	return t.Group(g.Name)
}

// Note is what is said behind the name of an entry, or "". inside counts the
// folders in a folder that is shown as a note; -1 when it cannot tell.
func (t *Text) Note(i core.Item, inside func(folder string) int) string {
	var notes []string
	switch i.Kind {
	case core.BrokenLink:
		notes = append(notes, t.Get("broken-link"))
	case core.Unreadable:
		notes = append(notes, t.Get("unreadable"))
	case core.Missing:
		notes = append(notes, t.Get("missing"))
	}
	for _, f := range i.Folded {
		count := "?"
		if n := inside(f.Name); n >= 0 {
			count = strconv.Itoa(n)
		}
		notes = append(notes, "+"+count+" "+f.Label)
	}
	return strings.Join(notes, " ")
}

// BuiltIn is the built-in group someone means by a name in any language, or "".
func BuiltIn(name string) string {
	for _, id := range builtIns() {
		if id == name {
			return id
		}
		for _, l := range Languages {
			if Of(l).words[id] == name {
				return id
			}
		}
	}
	return ""
}

// GroupNamed is the group someone means by a typed name. ok is false when that
// is none: a name for the entries without a group, or nothing at all.
func GroupNamed(typed string, c *core.Config) (name string, ok bool) {
	name = strings.TrimSpace(typed)
	if name == c.Rules.UngroupedLabel {
		return core.Ungrouped, false // also when there is no label and no name
	}
	if id := BuiltIn(name); id != "" {
		name = id
	}
	return name, name != "" && name != core.Ungrouped
}

// Means reports whether an answer is one of the words under key, in any language.
func Means(key, answer string) bool {
	return slices.ContainsFunc(Languages, func(l string) bool {
		return slices.ContainsFunc(strings.Fields(Of(l).words[key]), func(w string) bool { return strings.EqualFold(w, answer) })
	})
}
