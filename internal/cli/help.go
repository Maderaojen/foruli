package cli

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// usages is how each command with arguments is written.
var usages = map[string]string{
	"add":     "lsgr add GROUP ITEM...",
	"rm":      "lsgr rm ITEM...",
	"suggest": "lsgr suggest [--ai]",
	"shell":   "lsgr shell NAME",
	"setup":   "lsgr setup",
}

func (a *app) help(command string) string {
	t := func(key string) string { return a.text.Get(key) }
	var b strings.Builder
	table := func(title string, rows [][2]string) {
		wide := 0
		for _, r := range rows {
			wide = max(wide, runewidth.StringWidth(r[0]))
		}
		if title != "" {
			b.WriteString("\n" + t(title) + ":\n")
		} else {
			b.WriteString("\n")
		}
		for _, r := range rows {
			b.WriteString("  " + r[0] + strings.Repeat(" ", wide-runewidth.StringWidth(r[0])+2) + t(r[1]) + "\n")
		}
	}
	usage := func(lines ...string) {
		title := t("usage-title") + ": "
		b.WriteString("\n" + title + strings.Join(lines, "\n"+strings.Repeat(" ", runewidth.StringWidth(title))) + "\n")
	}
	help := [2]string{"-h, --help", "help-help"}
	items := [2]string{"ITEM...", "help-items-arg"}
	switch command {
	case "":
		b.WriteString("Foruli — " + t("about") + "\n")
		usage("lsgr [OPTIONS] [PATH]", "lsgr <COMMAND>")
		table("", [][2]string{{"[PATH]", "help-path"}})
		table("commands-title", [][2]string{{"add", "help-add"}, {"rm", "help-rm"}, {"suggest", "help-suggest"}, {"config", "help-config"}, {"setup", "help-setup"}, {"shell", "help-shell"}})
		table("options-title", [][2]string{
			{"-i, --interactive", "help-interactive"},
			{"-g, --groups", "help-groups"},
			{"-f, --filter GROUP", "help-filter"},
			{"-d, --folders", "help-folders"},
			{"-a, --all", "help-all"},
			{"-1, --one", "help-one"},
			{"    --show-missing", "help-missing"},
			{"    --json", "help-json"},
			help,
			{"-V, --version", "help-version"},
		})
	case "add":
		b.WriteString(t("help-add") + "\n")
		usage(usages[command])
		table("", [][2]string{{"GROUP", "help-group-arg"}, items})
		table("options-title", [][2]string{help})
	case "rm":
		b.WriteString(t("help-rm") + "\n")
		usage(usages[command])
		table("", [][2]string{items})
		table("options-title", [][2]string{help})
	case "suggest":
		b.WriteString(t("help-suggest") + "\n")
		usage(usages[command])
		table("options-title", [][2]string{{"    --ai", "help-ai"}, help})
	case "shell":
		b.WriteString(t("help-shell") + "\n")
		usage(usages[command])
		table("options-title", [][2]string{help})
	default:
		b.WriteString(t("help-"+command) + "\n")
		usage("lsgr " + command)
		table("options-title", [][2]string{help})
	}
	return b.String()
}
