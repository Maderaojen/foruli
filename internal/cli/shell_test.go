package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/text"
)

// The function takes the shell to the folder lsgr names, and passes on
// arguments, output and exit code. A stand-in plays lsgr.
func TestShellFunctionGoesToTheFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PowerShell is tried by hand")
	}
	target := filepath.Join(core.Real(t.TempDir()), "it's $HOME here")
	bin := t.TempDir()
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	program := "#!/bin/sh\necho \"args:$*\"\n[ \"$1\" = -i ] && printf %s \"$TARGET\" > \"$LSGR_CD_FILE\"\nexit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "lsgr"), []byte(program), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, s := range shells {
		if name == "powershell" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			shell, err := exec.LookPath(name)
			if err != nil {
				t.Skip(name + " is not installed")
			}
			code := "$?"
			if name == "fish" {
				code = "$status"
			}
			for args, folder := range map[string]string{"-i 'a b'": target, "-g": "/"} {
				run := exec.Command(shell, "-c", s.function+"\ncd /\nlsgr "+args+"\necho code:"+code+"\npwd")
				run.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TARGET="+target)
				out, err := run.CombinedOutput()
				want := "args:" + strings.ReplaceAll(args, "'", "") + "\ncode:3\n" + folder + "\n"
				if err != nil || string(out) != want {
					t.Errorf("%v\ngot  %q\nwant %q", err, out, want)
				}
			}
		})
	}
}

func TestSetupAddsTheLineOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("setup only prints the line there")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", "")
	t.Setenv("SHELL", "/bin/zsh")
	file := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(file, []byte("alias a=b"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	a := &app{text: text.New("en"), out: &out}
	for range 2 {
		if err := a.setup(); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(file)
	if !strings.HasPrefix(string(b), "alias a=b\n\n# ") || strings.Count(string(b), "lsgr shell zsh") != 1 {
		t.Errorf("%q", b)
	}
}

func TestAFolderNameCannotControlTheTerminal(t *testing.T) {
	t.Setenv(folderFile, "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/bash")
	for dir, want := range map[string]bool{"/x/it's": true, "/x/\x1b]52;c;eA==\a": false, "/x/\u009b2J": false, "/x/\x9b2J": false} {
		var out strings.Builder
		a := &app{text: text.Of("en"), out: &out}
		if err := a.goTo(dir); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(out.String(), "cd ") != want || strings.ContainsAny(out.String(), "\x1b\a\u009b") {
			t.Errorf("%q", out.String())
		}
	}
}

func TestTheLoginFileThatIsReadIsTheOneThatIsThere(t *testing.T) {
	home := t.TempDir()
	for _, want := range []string{".bash_profile", ".profile", ".bash_login"} {
		if want != ".bash_profile" { // when there is none
			if err := os.WriteFile(filepath.Join(home, want), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := filepath.Base(loginFile(home)); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func TestPwshIsPowerShell(t *testing.T) {
	t.Setenv("SHELL", "/usr/bin/pwsh")
	var out strings.Builder
	a := &app{text: text.Of("en"), out: &out}
	if err := a.setup(); err != nil || !strings.Contains(out.String(), shells["powershell"].line) {
		t.Errorf("%v %q", err, out.String())
	}
	if err := a.shell("pwsh"); err != nil {
		t.Error(err)
	}
}
