package core

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// ConfigVersion is the version of groups.toml this program reads and writes.
const ConfigVersion = 1

// List is one named list of the file: a group and its entries, or a file type
// and its extensions.
type List struct {
	Name  string
	Items []string
}

// Config is groups.toml with the defaults filled in.
type Config struct {
	Language string
	Rules    Rules
	Files    Files
	Global   []List
	Scopes   []Scope
}

// Rules decide what happens to folders nobody placed.
type Rules struct {
	Prefix          bool     `toml:"prefix"`
	Separators      []string `toml:"separators"`
	MinMembers      int      `toml:"min_members"`
	UngroupedLabel  string   `toml:"ungrouped_label"`
	UngroupedFirst  bool     `toml:"-"`
	FoldSuffixes    []string `toml:"fold_suffixes"`
	UngroupedPlaced string   `toml:"ungrouped_position"`
}

// Files says whether files are grouped by type, and which types there are.
type Files struct {
	Group bool
	Types []List
}

// Scope is one folder's own groups.
type Scope struct {
	Path         string
	Pinned       []string
	PinnedClosed bool // show only the heading of the pins
	Ungrouped    []string
	Groups       []List
}

// Names of built-in groups.
const (
	OtherFiles = "other-files"
	Ungrouped  = "ungrouped"
)

// BuiltInTypes are the file types known without configuration. Labels are in
// locales/.
var BuiltInTypes = []List{
	{"images", strings.Fields("jpg jpeg png gif webp heic heif avif bmp tif tiff svg ico raw cr2 cr3 nef arw dng psd ai fig sketch")},
	{"videos", strings.Fields("mp4 mov mkv avi webm m4v wmv flv mpg mpeg")},
	{"audio", strings.Fields("mp3 wav flac m4a aac ogg opus wma aiff mid")},
	{"documents", strings.Fields("md markdown txt rst adoc org tex pdf doc docx odt rtf pages ppt pptx odp key xls xlsx ods numbers epub")},
	{"data", strings.Fields("json jsonc json5 jsonl yaml yml toml ini conf cfg env xml plist csv tsv sql db sqlite sqlite3 parquet lock sum mod log")},
	{"code", strings.Fields("rs go py ipynb js mjs cjs jsx ts mts cts tsx vue svelte html htm css scss sass less c h cc cpp hpp m mm cs java kt kts gradle swift dart rb php lua pl r jl ex exs erl hs ml scala clj zig nim sh bash zsh fish ps1 bat cmd vim nix tf proto graphql")},
	{"archives", strings.Fields("zip tar gz tgz bz2 xz zst 7z rar jar iso img dmg pkg deb rpm msi exe apk ipa appimage")},
}

func extension(text string) string { return strings.ToLower(strings.TrimLeft(text, ".")) }

// table is the type names in display order, and the type of each extension. A
// type in the file replaces the built-in one of that name, and an extension it
// lists leaves the built-in type that had it.
func (f Files) table() ([]string, map[string]string) {
	var names []string
	byExtension := map[string]string{}
	for _, t := range BuiltInTypes {
		names = append(names, t.Name)
		if !slices.ContainsFunc(f.Types, func(l List) bool { return l.Name == t.Name }) {
			for _, e := range t.Items {
				byExtension[e] = t.Name
			}
		}
	}
	for _, t := range f.Types {
		if !slices.Contains(names, t.Name) {
			names = append(names, t.Name)
		}
		for _, e := range t.Items {
			byExtension[extension(e)] = t.Name
		}
	}
	return names, byExtension
}

// Default is the configuration without a file.
func Default() *Config {
	return &Config{
		Rules: Rules{Prefix: true, Separators: []string{"-"}, MinMembers: 2, UngroupedPlaced: "last"},
		Files: Files{Group: true},
	}
}

// Load reads file, or gives the defaults when there is none.
func Load(file string) (*Config, error) {
	if file == "" {
		return Default(), nil
	}
	text, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return nil, Fail("config-read", "file", Short(file), "reason", reason(err))
	}
	c, fail := Parse(string(text))
	if fail != nil {
		return nil, fail.with("file", Short(file))
	}
	return c, nil
}

// reason is what the system said, without the path that our text already has.
func reason(err error) string {
	var p *fs.PathError
	if errors.As(err, &p) {
		return p.Err.Error()
	}
	return err.Error()
}

// document is the file as it is written.
type document struct {
	Version  *int   `toml:"version"`
	Language string `toml:"language"`
	Rules    Rules  `toml:"rules"`
	Files    struct {
		Group bool                `toml:"group"`
		Types map[string][]string `toml:"types"`
	} `toml:"files"`
	Global struct {
		Groups map[string][]string `toml:"groups"`
	} `toml:"global"`
	Scopes []struct {
		Path      string              `toml:"path"`
		Pinned    []string            `toml:"pinned"`
		Closed    bool                `toml:"pinned_closed"`
		Ungrouped []string            `toml:"ungrouped"`
		Groups    map[string][]string `toml:"groups"`
	} `toml:"scopes"`
}

// Parse reads the text of a groups.toml.
func Parse(text string) (*Config, *Error) {
	syntax := func(err error) *Error {
		var p toml.ParseError
		if errors.As(err, &p) {
			return Fail("config-syntax", "reason", strings.TrimSpace(p.ErrorWithPosition()))
		}
		return Fail("config-syntax", "reason", err.Error())
	}
	// Read the version alone first: a newer file may hold what we do not know.
	var head struct {
		Version *int `toml:"version"`
	}
	if _, err := toml.Decode(text, &head); err != nil {
		return nil, syntax(err)
	}
	if head.Version != nil && *head.Version != ConfigVersion {
		return nil, Fail("config-version", "version", strconv.Itoa(*head.Version))
	}

	c := Default()
	var d document
	d.Rules, d.Files.Group = c.Rules, c.Files.Group
	meta, err := toml.Decode(text, &d)
	if err != nil {
		return nil, syntax(err)
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return nil, Fail("config-unknown", "name", unknown[0].String())
	}

	c.Language, c.Rules, c.Files.Group = d.Language, d.Rules, d.Files.Group
	switch d.Rules.UngroupedPlaced {
	case "first":
		c.Rules.UngroupedFirst = true
	case "last":
	default:
		return nil, Fail("config-position", "value", d.Rules.UngroupedPlaced)
	}
	order := keyOrder(meta)
	c.Files.Types = inOrder(d.Files.Types, order["files.types"])
	c.Global = inOrder(d.Global.Groups, order["global.groups"])
	for i, s := range d.Scopes {
		c.Scopes = append(c.Scopes, Scope{s.Path, s.Pinned, s.Closed, s.Ungrouped, inOrder(s.Groups, order["scopes."+strconv.Itoa(i)])})
	}
	return c, c.check()
}

// keyOrder is the names in each list table, as written: Go maps have no order.
func keyOrder(meta toml.MetaData) map[string][]string {
	order := map[string][]string{}
	scope := -1
	for _, key := range meta.Keys() {
		switch {
		case len(key) == 1 && key[0] == "scopes":
			scope++
		case len(key) == 3 && key[0] == "scopes" && key[1] == "groups":
			at := "scopes." + strconv.Itoa(scope)
			order[at] = append(order[at], key[2])
		case len(key) == 3:
			at := key[0] + "." + key[1]
			order[at] = append(order[at], key[2])
		}
	}
	return order
}

func inOrder(lists map[string][]string, order []string) []List {
	var out []List
	add := func(name string) {
		if items, ok := lists[name]; ok && !slices.ContainsFunc(out, func(l List) bool { return l.Name == name }) {
			out = append(out, List{name, items})
		}
	}
	for _, name := range order {
		add(name)
	}
	for _, name := range slices.Sorted(maps.Keys(lists)) {
		add(name)
	}
	return out
}

func (c *Config) check() *Error {
	if slices.Contains(c.Rules.Separators, "") || slices.Contains(c.Rules.FoldSuffixes, "") {
		return Fail("config-empty-text")
	}
	if err := unique(c.Global, nil, "[global.groups]"); err != nil {
		return err
	}
	types := map[string]string{}
	for _, t := range c.Files.Types {
		for _, e := range t.Items {
			e = extension(e)
			if first, ok := types[e]; ok && first != t.Name {
				return Fail("config-extension-twice", "extension", e, "first", first, "second", t.Name)
			}
			types[e] = t.Name
		}
	}
	seen := map[string]bool{}
	for _, s := range c.Scopes {
		if !filepath.IsAbs(expand(s.Path)) {
			return Fail("config-relative-path", "path", s.Path)
		}
		if real := Real(s.Path); seen[real] {
			return Fail("config-scope-twice", "path", s.Path)
		} else {
			seen[real] = true
		}
		if err := unique(s.Groups, s.Ungrouped, s.Path); err != nil {
			return err
		}
	}
	return nil
}

// unique checks that every entry is in at most one place of groups and ungrouped.
func unique(groups []List, ungrouped []string, place string) *Error {
	seen := map[string]string{}
	for _, item := range ungrouped {
		seen[item] = Ungrouped
	}
	for _, g := range groups {
		if strings.TrimSpace(g.Name) == "" {
			return Fail("config-empty-text")
		}
		for _, item := range g.Items {
			if first, ok := seen[item]; ok && first != g.Name {
				return Fail("config-item-twice", "item", item, "first", first, "second", g.Name, "place", place)
			}
			seen[item] = g.Name
		}
	}
	return nil
}

// Scope is the folder's own groups, or nil.
func (c *Config) Scope(dir string) *Scope {
	paths := make([]string, len(c.Scopes))
	for i, s := range c.Scopes {
		paths[i] = s.Path
	}
	if at := folderAt(paths, dir); at >= 0 {
		return &c.Scopes[at]
	}
	return nil
}

// parseText reads one TOML string as it is written, with its quotes.
func parseText(written string) (string, error) {
	var d struct{ V string }
	_, err := toml.Decode("V = "+written, &d)
	return d.V, err
}
