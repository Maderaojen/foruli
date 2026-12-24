package core

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// markers are files that tell what a folder is, and the group name to propose.
var markers = []struct{ file, kind string }{
	{"Cargo.toml", "rust"},
	{"go.mod", "go"},
	{"pubspec.yaml", "flutter"},
	{"Package.swift", "swift"},
	{"pyproject.toml", "python"},
	{"requirements.txt", "python"},
	{"setup.py", "python"},
	{"pom.xml", "java"},
	{"build.gradle", "java"},
	{"build.gradle.kts", "java"},
	{"Gemfile", "ruby"},
	{"composer.json", "php"},
	{"package.json", "javascript"},
}

// Proposal is a group that could be made.
type Proposal struct {
	Name   string
	ByWord bool // the names share a word; otherwise the same kind of project
	Items  []string
}

// Suggest proposes groups: shared words in the names first, then the kind of
// project for the rest. Every folder is in at most one. It never writes.
func Suggest(dir string, folders []string) []Proposal {
	out, rest := propose(folders, true, words)
	kinds, _ := propose(rest, false, func(name string) []string {
		if k := projectKind(filepath.Join(dir, name)); k != "" {
			return []string{k}
		}
		return nil
	})
	return append(out, kinds...)
}

// propose takes the largest group first; what it takes is not counted again.
func propose(folders []string, byWord bool, keys func(string) []string) ([]Proposal, []string) {
	groups := map[string][]string{}
	for _, f := range folders {
		for _, k := range keys(f) {
			groups[k] = append(groups[k], f)
		}
	}
	rest := slices.Clone(folders)
	var out []Proposal
	for {
		best := ""
		for name, items := range groups {
			if len(items) >= 2 && (best == "" || cmp.Or(cmp.Compare(len(groups[best]), len(items)), cmp.Compare(name, best)) < 0) {
				best = name
			}
		}
		if best == "" {
			return out, rest
		}
		taken := groups[best]
		out = append(out, Proposal{best, byWord, taken})
		isTaken := func(f string) bool { return slices.Contains(taken, f) }
		rest = slices.DeleteFunc(rest, isTaken)
		delete(groups, best)
		for name, items := range groups {
			groups[name] = slices.DeleteFunc(slices.Clone(items), isTaken)
		}
	}
}

func words(name string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		isNumber := strings.IndexFunc(w, func(r rune) bool { return !unicode.IsNumber(r) }) < 0
		if utf8.RuneCountInString(w) >= 3 && !isNumber && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func projectKind(dir string) string {
	entries, err := Scan(dir, false)
	if err != nil {
		return ""
	}
	names := map[string]bool{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name, ".xcodeproj") {
			return "swift"
		}
		names[e.Name] = true
	}
	for _, m := range markers {
		if names[m.file] {
			return m.kind
		}
	}
	return ""
}
