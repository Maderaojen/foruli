package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/Maderaojen/foruli/internal/terminaltest"
)

func readme(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// What the READMEs show under commands is what a terminal shows after them.
func TestTheExamplesOfTheReadmesAreTrue(t *testing.T) {
	examples := regexp.MustCompile("(?s)```sh\n([^`]*)```\n\n```text\n([^`]*)```")
	for file, language := range map[string]string{"README.md": "en", "README.zh-TW.md": "zh-TW"} {
		t.Run(file, func(t *testing.T) {
			found := examples.FindAllStringSubmatch(readme(t, file), -1)
			if len(found) < 2 {
				t.Fatalf("%d examples", len(found))
			}
			commands, want := "set -e\n", ""
			for _, f := range found {
				commands += f[1]
				want += f[2]
			}

			home, bin := t.TempDir(), t.TempDir()
			if err := os.Symlink(program, filepath.Join(bin, "lsgr")); err != nil {
				t.Fatal(err)
			}
			person, side := terminaltest.Open(t)
			defer person.Close()
			shell := exec.Command("/bin/sh", "-c", commands)
			shell.Dir = home
			shell.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME=", "LSGR_LANG="+language, "TERM=screen", "PATH="+bin+":"+os.Getenv("PATH"))
			shell.Stdin, shell.Stdout, shell.Stderr = side, side, side
			if err := shell.Start(); err != nil {
				t.Fatal(err)
			}
			side.Close()
			shown, _ := io.ReadAll(person) // ends with an error when nobody writes any more
			if err := shell.Wait(); err != nil {
				t.Errorf("%v: %s", err, shown)
			}
			if got := strings.ReplaceAll(ansi.Strip(string(shown)), "\r\n", "\n"); got != want {
				t.Errorf("got:\n%s\nthe README says:\n%s", got, want)
			}
		})
	}
}

// Apart from the words, the two READMEs have the same parts and commands.
func TestTheReadmesSayTheSame(t *testing.T) {
	shape := func(name string) (parts []string) {
		inCommands := false
		for _, line := range strings.Split(readme(t, name), "\n") {
			switch {
			case strings.HasPrefix(line, "```"):
				inCommands = line == "```sh" || line == "```powershell"
			case inCommands:
				command, _, _ := strings.Cut(line, " #")
				parts = append(parts, strings.TrimSpace(command))
			case strings.HasPrefix(line, "#"):
				level, _, _ := strings.Cut(line, " ")
				parts = append(parts, level)
			case strings.HasPrefix(line, "| "), strings.HasPrefix(line, "- **"):
				parts = append(parts, line[:1])
			}
		}
		return parts
	}
	en, zh := shape("README.md"), shape("README.zh-TW.md")
	if strings.Join(en, "\n") != strings.Join(zh, "\n") {
		t.Errorf("README.md:\n%q\nREADME.zh-TW.md:\n%q", en, zh)
	}
}
