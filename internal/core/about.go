package core

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var readmes = []string{"readme.md", "readme.markdown", "readme", "readme.txt", "readme.rst", "readme.org", "readme.adoc"}

// About is what the README among entries says dir is: its first paragraph of
// plain text, on one line, or "".
func About(dir string, entries []Entry) string {
	best, name := len(readmes), ""
	for _, e := range entries {
		if rank := slices.Index(readmes, strings.ToLower(e.Name)); e.Kind == File && rank >= 0 && rank < best {
			best, name = rank, e.Name
		}
	}
	if name == "" {
		return ""
	}
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16<<10))
	if err != nil {
		return ""
	}
	return firstParagraph(strings.ToValidUTF8(string(b), ""))
}

var (
	underline = regexp.MustCompile(`^(=+|-+|~+|\*+)$`)
	notProse  = regexp.MustCompile(`^(#|>|\||<|!\[|\[!\[|\[[^\]]+\]:|[-*+] |\d+[.)] |\.\. |:\w|=+ |\* |---)`)
	links     = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	emphasis  = regexp.MustCompile("\\*\\*|__|`")
)

func firstParagraph(text string) string {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	if rest, ok := strings.CutPrefix(text, "---\n"); ok { // front matter
		if _, after, ok := strings.Cut(rest, "\n---\n"); ok {
			text = after
		}
	}
	var paragraph []string
	fenced := false
	for line := range strings.Lines(text + "\n\n") {
		trimmed := strings.TrimSpace(line)
		fence := strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
		switch {
		case fence:
			fenced = !fenced
		case fenced:
			continue
		case underline.MatchString(trimmed): // what is above it is a heading
			paragraph = nil
			continue
		case len(paragraph) == 0 && (notProse.MatchString(trimmed) || strings.HasPrefix(line, "    ")):
			continue
		case trimmed != "":
			paragraph = append(paragraph, trimmed)
			continue
		}
		if s := oneLine(paragraph); s != "" {
			return s
		}
		paragraph = nil
	}
	return ""
}

// oneLine joins lines, with a space unless Chinese or Japanese meet there, and
// drops the Markdown.
func oneLine(lines []string) string {
	var s string
	for _, l := range lines {
		last, _ := utf8.DecodeLastRuneInString(s)
		next, _ := utf8.DecodeRuneInString(l)
		if s != "" && !(noSpaces(last) && noSpaces(next)) {
			s += " "
		}
		s += l
	}
	return strings.TrimSpace(emphasis.ReplaceAllString(links.ReplaceAllString(s, "$1"), ""))
}

func noSpaces(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef
}
