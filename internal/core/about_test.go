package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAboutIsTheFirstParagraphOfPlainText(t *testing.T) {
	for text, want := range map[string]string{
		"# lsgr\n\nGroup the folders\nin your *terminal*.\n\nMore.\n":                   "Group the folders in your *terminal*.",
		"# 名稱\n\n所有專案共用的\n開發規範，用 `git` 管理。\n":                                           "所有專案共用的開發規範，用 git 管理。",
		"[![build](x.svg)](y)\n<p>logo</p>\n\n- a list\n\nSee **the** [guide](g.md).\n": "See the guide.",
		"Title\n=====\n\nWhat it is.\n":                                                 "What it is.",
		"---\ntitle: x\n---\n# X\n\nIt works.":                                          "It works.",
		"# X\n\n```sh\nmake\n```\n\n    indented code\n\nBuilds it.\n":                  "Builds it.",
		"# Only a heading\n": "",
		"":                   "",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("the worse one"), 0o644); err != nil {
			t.Fatal(err)
		}
		entries, err := Scan(dir, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := About(dir, entries); got != want {
			t.Errorf("%q\ngot  %q\nwant %q", text, got, want)
		}
	}
}
