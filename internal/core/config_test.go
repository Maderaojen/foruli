package core

import (
	"os"
	"reflect"
	"testing"
)

func parse(t *testing.T, text string) *Config {
	t.Helper()
	c, err := Parse(text)
	if err != nil {
		t.Fatalf("%s %v in:\n%s", err.Code, err.Args, text)
	}
	return c
}

func example(t *testing.T) *Config {
	t.Helper()
	text, err := os.ReadFile("../../examples/groups.toml")
	if err != nil {
		t.Fatal(err)
	}
	return parse(t, string(text))
}

func TestExampleLoads(t *testing.T) {
	c := example(t)
	want := []List{{"shop", []string{"shop-api", "shop-web", "billing"}}, {"tools", []string{"dotfiles", "scripts"}}}
	if !reflect.DeepEqual(c.Scopes[0].Groups, want) {
		t.Errorf("groups: %v", c.Scopes[0].Groups)
	}
	if !reflect.DeepEqual(c.Scopes[0].Ungrouped, []string{"shop-notes"}) {
		t.Errorf("ungrouped: %v", c.Scopes[0].Ungrouped)
	}
}

func TestExampleShowsTheDefaults(t *testing.T) {
	c := example(t)
	c.Rules.FoldSuffixes = nil // [] in the file
	if !reflect.DeepEqual(c.Rules, Default().Rules) {
		t.Errorf("%+v is not %+v", c.Rules, Default().Rules)
	}
}

func TestGroupsKeepTheirOrder(t *testing.T) {
	c := parse(t, "[[scopes]]\npath = '~/a'\n[scopes.groups]\nz = ['1']\nb = ['2']\n[[scopes]]\npath = '~/b'\n[scopes.groups]\ny = ['1']\na = ['2']\n")
	names := func(l []List) (n string) {
		for _, g := range l {
			n += g.Name
		}
		return n
	}
	if got := names(c.Scopes[0].Groups) + " " + names(c.Scopes[1].Groups); got != "zb ya" {
		t.Error(got)
	}
}

func TestErrorsHaveTheirCode(t *testing.T) {
	for text, want := range map[string]string{
		"version = 2\nnew_thing = 1":                          "config-version",
		"nonsense = 1":                                        "config-unknown",
		"[rules]\nungrouped_position = 'middle'":              "config-position",
		"not toml [":                                          "config-syntax",
		"[global.groups]\na = ['x']\nb = ['x']":               "config-item-twice",
		"[[scopes]]\npath = 'work'":                           "config-relative-path",
		"[[scopes]]\npath = '~/w'\n[[scopes]]\npath = '~/w/'": "config-scope-twice",
		"[files.types]\na = ['x']\nb = ['.X']":                "config-extension-twice",
		"[rules]\nseparators = ['']":                          "config-empty-text",
	} {
		if _, err := Parse(text); err == nil || err.Code != want {
			t.Errorf("%q gives %v, want %s", text, err, want)
		}
	}
}

func TestBuiltInExtensionsAreListedOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range BuiltInTypes {
		for _, e := range l.Items {
			if seen[e] {
				t.Errorf("%s is listed twice", e)
			}
			seen[e] = true
		}
	}
}

func TestATypeInTheFileTakesItsExtensions(t *testing.T) {
	names, table := parse(t, "[files.types]\ndesign = ['.PSD', 'fig']\naudio = ['mp3']").Files.table()
	if names[len(names)-1] != "design" || table["psd"] != "design" || table["png"] != "images" || table["mp3"] != "audio" || table["wav"] != "" {
		t.Errorf("%v %v", names, table)
	}
}
