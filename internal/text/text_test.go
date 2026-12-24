package text

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Maderaojen/foruli/internal/core"
)

func TestLanguagesHaveTheSameTextsAndDetails(t *testing.T) {
	details := func(s string) string {
		found := regexp.MustCompile(`{[a-z]+}`).FindAllString(s, -1)
		slices.Sort(found)
		return strings.Join(slices.Compact(found), "")
	}
	en, zh := Of("en").words, Of("zh-TW").words
	for key, s := range en {
		if zh[key] == "" || details(s) != details(zh[key]) {
			t.Errorf("%s: %q, %q", key, s, zh[key])
		}
	}
	if len(en) != len(zh) {
		t.Errorf("%d and %d texts", len(en), len(zh))
	}
}

// Every code and key in the source has its text.
func TestEveryUsedTextExists(t *testing.T) {
	words := Of("en").words
	for pattern, prefix := range map[string]string{`Fail\("([a-z-]+)"`: "error.", `(?:[tT]ext\.Get|\bt|say|Means)\((?:true, |false, )?"([a-z-]+)"[,)]`: ""} {
		for _, dir := range []string{"../core/", "../ai/", "../cli/", "../tui/"} {
			files, _ := os.ReadDir(dir)
			for _, f := range files {
				source, _ := os.ReadFile(dir + f.Name())
				for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(string(source), -1) {
					if words[prefix+m[1]] == "" {
						t.Errorf("%s%s: no text %q", dir, f.Name(), prefix+m[1])
					}
				}
			}
		}
	}
}

func TestLanguageNames(t *testing.T) {
	for given, want := range map[string]string{"zh_TW.UTF-8": "zh-TW", "zh-Hant-TW": "zh-TW", "zh-CN": "en", "en_US": "en", "C": "en", "": "en"} {
		if got := pick(given); got != want {
			t.Errorf("%q gives %s", given, got)
		}
	}
}

func TestBuiltInNamesInAnyLanguage(t *testing.T) {
	for given, want := range map[string]string{"圖片": "images", "images": "images", "未分組": core.Ungrouped, "games": ""} {
		if got := BuiltIn(given); got != want {
			t.Errorf("%q gives %q", given, got)
		}
	}
}

func TestAValueWithBracesIsSafe(t *testing.T) {
	if got := fill("{a} and {b}", map[string]string{"a": "{b}", "b": "x"}); got != "{b} and x" {
		t.Error(got)
	}
}

func TestGroupNamed(t *testing.T) {
	c := core.Default()
	c.Rules.UngroupedLabel = "later"
	for typed, want := range map[string]string{" games ": "games", "圖片": "images", "images": "images", "ungrouped": "", "未分組": "", "later": "", " ": ""} {
		if got, ok := GroupNamed(typed, c); ok != (want != "") || ok && got != want {
			t.Errorf("%q gives %q, %v", typed, got, ok)
		}
	}
}
