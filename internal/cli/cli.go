// Package cli is lsgr's commands: arguments in, text or JSON out.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/colorprofile"
	"github.com/mattn/go-isatty"
	"github.com/muesli/termenv"
	"github.com/spf13/pflag"

	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
	"github.com/Maderaojen/foruli/internal/tui"
)

// version is set by scripts/build.sh; `go install` leaves it to the module's.
var version = ""

func versionText() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "dev"
}

type app struct {
	file   string
	config *core.Config
	text   *text.Text
	out    io.Writer
}

// Run is the whole program; it returns the exit code.
func Run(args []string) int {
	restore, _ := termenv.EnableVirtualTerminalProcessing(termenv.NewOutput(os.Stdout))
	if restore != nil {
		defer restore()
	}
	a := &app{file: core.ConfigFile(), out: colorprofile.NewWriter(os.Stdout, os.Environ())}
	config, err := core.Load(a.file)
	language := ""
	if err == nil {
		language = config.Language
	}
	a.config, a.text = config, text.New(language)

	// Help works even when the configuration does not.
	if err := a.run(args, err); err != nil {
		if errors.Is(err, syscall.EPIPE) {
			return 0 // lsgr | head
		}
		fmt.Fprintf(os.Stderr, "lsgr: %s\n", safeLines(a.text.Error(err)))
		return 1
	}
	return 0
}

type options struct {
	groups, folders, all, one, missing, json, interactive, help, version, ai bool
	filter                                                                   string
}

func (a *app) run(args []string, configError error) error {
	command := ""
	if len(args) > 0 && slices.Contains([]string{"add", "rm", "suggest", "config", "setup", "shell"}, args[0]) {
		command, args = args[0], args[1:]
	}
	var o options
	flags := pflag.NewFlagSet("lsgr", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	flags.BoolVarP(&o.help, "help", "h", false, "")
	if command == "" {
		flags.BoolVarP(&o.groups, "groups", "g", false, "")
		flags.StringVarP(&o.filter, "filter", "f", "", "")
		flags.BoolVarP(&o.folders, "folders", "d", false, "")
		flags.BoolVarP(&o.all, "all", "a", false, "")
		flags.BoolVarP(&o.one, "one", "1", false, "")
		flags.BoolVar(&o.missing, "show-missing", false, "")
		flags.BoolVar(&o.json, "json", false, "")
		flags.BoolVarP(&o.interactive, "interactive", "i", false, "")
		flags.BoolVarP(&o.version, "version", "V", false, "")
	}
	if command == "suggest" {
		flags.BoolVar(&o.ai, "ai", false, "")
	}
	bad := func(reason string) error { return core.Fail("bad-usage", "reason", reason) }
	if err := flags.Parse(args); err != nil {
		return bad(a.flagError(err))
	}
	names := flags.Args()
	switch {
	case o.help:
		return a.print(a.help(command))
	case o.version:
		return a.print("Foruli (lsgr) " + versionText() + "\n")
	case command == "config":
		if a.file == "" {
			return core.Fail("no-home")
		}
		return a.print(a.file + "\n")
	case configError != nil && command != "shell" && command != "setup":
		return configError
	}
	least, most := map[string]int{"add": 2, "rm": 1, "shell": 1}[command], map[string]int{"suggest": 0, "setup": 0, "shell": 1, "": 1}
	if limit, ok := most[command]; len(names) < least || ok && len(names) > limit {
		if command == "" {
			return bad(a.text.Get("usage-one-folder"))
		}
		return core.Fail("usage", "usage", usages[command], "command", command)
	}
	switch command {
	case "add":
		return a.add(names[0], names[1:])
	case "rm":
		return a.remove(names)
	case "suggest":
		if o.ai {
			return a.interactive(".", o)
		}
		return a.suggest()
	case "setup":
		return a.setup()
	case "shell":
		return a.shell(names[0])
	}
	if o.groups && flags.Changed("filter") {
		return bad(a.text.Get("usage-together"))
	}
	dir := "."
	if len(names) > 0 {
		dir = names[0]
	}
	if o.interactive {
		return a.interactive(dir, o)
	}
	return a.list(dir, o, flags.Changed("filter"))
}

// flagError is what is wrong with the options, in the person's language.
func (a *app) flagError(err error) string {
	option := func(name, short string) string {
		if short != "" {
			return "-" + name
		}
		return "--" + name
	}
	var unknown *pflag.NotExistError
	var alone *pflag.ValueRequiredError
	switch {
	case errors.As(err, &unknown):
		return a.text.Get("usage-unknown", "option", option(unknown.GetSpecifiedName(), unknown.GetSpecifiedShortnames()))
	case errors.As(err, &alone):
		return a.text.Get("usage-value", "option", option(alone.GetSpecifiedName(), alone.GetSpecifiedShortnames()))
	}
	return err.Error()
}

func (a *app) interactive(given string, o options) error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		command := "lsgr -i"
		if o.ai {
			command = "lsgr suggest --ai"
		}
		return core.Fail("no-terminal", "command", command)
	}
	dir := core.Real(given)
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return core.Fail("not-a-folder", "path", core.Short(dir))
	}
	file, setup := offer()
	to, err := tui.Run(tui.Options{SetupFile: file, Setup: setup, Dir: dir, File: a.file, Config: a.config, Text: a.text, Hidden: o.all, Folders: o.folders, Assist: o.ai})
	if err != nil || to == "" {
		return err
	}
	return a.goTo(to)
}

func (a *app) print(s string) error {
	_, err := io.WriteString(a.out, s)
	return err
}

func (a *app) say(key string, pairs ...string) error {
	return a.print(safe(a.text.Get(key, pairs...)) + "\n")
}

func (a *app) list(given string, o options, filtered bool) error {
	dir := core.Real(given)
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return core.Fail("not-a-folder", "path", core.Short(dir))
	}
	entries, err := core.Scan(dir, true)
	if err != nil {
		if _, stat := os.Lstat(given); os.IsNotExist(stat) && !strings.ContainsAny(given, `/\`) {
			return core.Fail("no-folder", "name", given) // perhaps a command, or a typing mistake
		}
		return err
	}
	v := view{dir: dir, text: a.text, config: a.config}
	v.groups, v.pins, v.closed = core.Show(dir, entries, a.config, core.ShowOptions{Hidden: o.all, Folders: o.folders, Missing: o.missing})
	if filtered {
		var labels []string
		for _, g := range v.groups {
			labels = append(labels, v.label(g))
		}
		id := text.BuiltIn(o.filter)
		v.groups = slices.DeleteFunc(v.groups, func(g core.Group) bool {
			return g.Name != o.filter && v.label(g) != o.filter && (id == "" || g.Name != id)
		})
		v.pins = nil
		if len(v.groups) == 0 {
			return core.Fail("no-group", "name", o.filter, "groups", strings.Join(labels, ", "))
		}
	}
	switch {
	case o.json:
		return a.print(v.json())
	case o.groups:
		return a.print(v.counts())
	case filtered && isTerminal(os.Stdout):
		return a.print(v.names(true))
	case filtered:
		// For another program: a.out would take what looks like colours out of names.
		_, err := io.WriteString(os.Stdout, v.names(false))
		return err
	}
	return a.print(v.full(o.one))
}

func isTerminal(f *os.File) bool {
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}

func (a *app) add(group string, items []string) error {
	if strings.TrimSpace(group) == "" {
		return core.Fail("empty-group")
	}
	id, ok := text.GroupNamed(group, a.config)
	dir := core.Real(".")
	names, err := namesIn(dir, items)
	if err != nil {
		return err
	}
	if !ok {
		return core.Fail("reserved-group", "items", strings.Join(names, " "))
	}
	for i, n := range names {
		if names[i], ok = core.OnDisk(dir, n); !ok {
			return core.Fail("no-item", "item", n)
		}
	}
	said := "added"
	if s := a.config.Scope(dir); s != nil && s.Has(id, names) {
		said = "added-already"
	} else if err := (core.Store{File: a.file}).Add(dir, id, names); err != nil {
		return err
	}
	return a.say(said, "items", strings.Join(names, ", "), "group", a.text.Group(id))
}

func (a *app) remove(items []string) error {
	dir := core.Real(".")
	names, err := namesIn(dir, items)
	if err != nil {
		return err
	}
	if err := core.TakeOut(core.Store{File: a.file}, a.config, dir, names); err != nil {
		return err
	}
	return a.say("removed", "items", strings.Join(names, ", "))
}

func (a *app) suggest() error {
	dir := core.Real(".")
	entries, err := core.Scan(dir, false)
	if err != nil {
		return err
	}
	var keptOut []string
	if s := a.config.Scope(dir); s != nil {
		keptOut = s.Ungrouped
	}
	var folders []string
	for _, g := range core.Resolve(dir, entries, a.config, false) {
		for _, i := range g.Items {
			if g.Source == core.FromNothing && i.Kind == core.Folder && utf8.ValidString(i.Name) && !slices.Contains(keptOut, i.Name) {
				folders = append(folders, i.Name)
			}
		}
	}
	proposals := core.Suggest(dir, folders)
	if len(proposals) == 0 {
		return a.say("suggest-none")
	}
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		for _, p := range proposals {
			if err := a.print(a.proposal(p) + "\n"); err != nil {
				return err
			}
		}
		return a.say("suggest-not-saved")
	}
	return a.choose(dir, proposals, os.Stdin)
}

// proposal is a group that could be made, as a person sees it.
func (a *app) proposal(p core.Proposal) string {
	key := "suggest-kind"
	if p.ByWord {
		key = "suggest-word"
	}
	s := safe(a.text.Get(key, "name", p.Name)) + "\n"
	for _, i := range p.Items {
		s += "  " + safe(i) + "\n"
	}
	return s
}

// choose asks about each proposal and saves those that are wanted.
func (a *app) choose(dir string, proposals []core.Proposal, in io.Reader) error {
	answers := bufio.NewScanner(in)
	saved := 0
	for _, p := range proposals {
		if err := a.print(a.proposal(p)); err != nil {
			return err
		}
		name, more, err := a.answer(p.Name, answers)
		if err != nil {
			return err
		}
		if name != "" {
			if err := (core.Store{File: a.file}).Add(dir, name, p.Items); err != nil {
				return err
			}
			saved++
		}
		if !more {
			break
		}
	}
	return a.say("suggest-saved", "count", strconv.Itoa(saved))
}

// answer asks until it is clear what the group called proposed becomes: name is
// "" when it is not wanted, and more is false when that goes for the rest too.
func (a *app) answer(proposed string, answers *bufio.Scanner) (name string, more bool, err error) {
	for {
		if err := a.print(a.text.Get("suggest-ask")); err != nil {
			return "", false, err
		}
		if !answers.Scan() {
			return "", false, a.print("\n")
		}
		said := strings.TrimSpace(answers.Text())
		switch {
		case said == "" || text.Means("suggest-no", said):
			return "", true, nil
		case text.Means("suggest-yes", said):
			return proposed, true, nil
		case text.Means("suggest-quit", said):
			return "", false, nil
		}
		// An arrow key arrives as control characters.
		odd := !utf8.ValidString(said) || strings.ContainsFunc(said, unicode.IsControl)
		if odd || text.Means("suggest-what", said) {
			err = a.say("suggest-explain", "name", proposed)
		} else if name, ok := text.GroupNamed(said, a.config); ok {
			return name, true, nil
		} else {
			err = a.say("suggest-reserved", "name", said)
		}
		if err != nil {
			return "", false, err
		}
	}
}

// namesIn is the names of items, each of which has to be directly in dir.
func namesIn(dir string, items []string) ([]string, error) {
	var names []string
	for _, item := range items {
		clean := filepath.Clean(item) // also drops the / completion puts after a folder
		name := filepath.Base(clean)
		if name == "." || name == ".." || name == string(filepath.Separator) || !core.SameFolder(filepath.Dir(clean), dir) {
			return nil, core.Fail("item-elsewhere", "item", item)
		}
		if !utf8.ValidString(name) {
			return nil, core.Fail("item-name", "item", item)
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}
