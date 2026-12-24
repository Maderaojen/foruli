package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/Maderaojen/foruli/internal/core"
)

// A program cannot change the folder of the shell that started it. The shell
// function hands lsgr a file; lsgr writes the folder there, the function goes.
const folderFile = "LSGR_CD_FILE"

const posixFunction = `lsgr() {
  local file folder code
  file="$(mktemp "${TMPDIR:-/tmp}/lsgr.XXXXXX")" || { command lsgr "$@"; return; }
  LSGR_CD_FILE="$file" command lsgr "$@"
  code=$?
  folder="$(cat "$file")"
  rm -f "$file"
  if [ -n "$folder" ]; then cd -- "$folder" || return; fi
  return $code
}
`

const fishFunction = `function lsgr
  set -l file (mktemp); or begin; command lsgr $argv; return; end
  LSGR_CD_FILE=$file command lsgr $argv
  set -l code $status
  set -l folder (cat $file | string collect)
  rm -f $file
  if test -n "$folder"; cd -- $folder; or return; end
  return $code
end
`

const powershellFunction = `function lsgr {
  $program = (Get-Command lsgr -CommandType Application | Select-Object -First 1).Source
  $file = New-TemporaryFile
  $env:LSGR_CD_FILE = $file.FullName
  try { & $program @args } finally { $env:LSGR_CD_FILE = $null }
  $folder = Get-Content -LiteralPath $file.FullName -Raw -Encoding utf8
  Remove-Item -LiteralPath $file.FullName
  if ($folder) { Set-Location -LiteralPath $folder }
}
`

// shells: the function, and the line that loads it.
var shells = map[string]struct{ function, line string }{
	"bash":       {posixFunction, `command -v lsgr >/dev/null && eval "$(command lsgr shell bash)"`},
	"zsh":        {posixFunction, `command -v lsgr >/dev/null && eval "$(command lsgr shell zsh)"`},
	"fish":       {fishFunction, `command -q lsgr; and command lsgr shell fish | source`},
	"powershell": {powershellFunction, `lsgr shell powershell | Out-String | Invoke-Expression`},
}

func (a *app) shell(name string) error {
	s, ok := shells[shellName(name)]
	if !ok {
		return core.Fail("no-shell", "name", name)
	}
	return a.print(s.function)
}

// startupFile is the file name's shell reads, or "" when that is not certain.
func startupFile(name string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	folder := func(key, other string) string {
		if v := os.Getenv(key); filepath.IsAbs(v) {
			return v
		}
		return other
	}
	switch name {
	case "bash":
		// Terminals on a Mac start a login shell, which skips .bashrc.
		if runtime.GOOS == "darwin" {
			return loginFile(home)
		}
		return filepath.Join(home, ".bashrc")
	case "zsh":
		return filepath.Join(folder("ZDOTDIR", home), ".zshrc")
	case "fish":
		return filepath.Join(folder("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "fish", "conf.d", "lsgr.fish")
	}
	return ""
}

// loginFile is the first of the files a bash login shell looks for. It reads only
// that one: making an earlier one would switch off what a person has.
func loginFile(home string) string {
	names := []string{".bash_profile", ".bash_login", ".profile"}
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(home, n)); err == nil {
			return filepath.Join(home, n)
		}
	}
	return filepath.Join(home, names[0])
}

// shellName is the name in shells of the program called name.
func shellName(name string) string {
	if name == "pwsh" {
		return "powershell"
	}
	return name
}

// loginShell is the name of the person's shell.
func loginShell() string {
	name := strings.TrimSuffix(filepath.Base(os.Getenv("SHELL")), ".exe")
	if runtime.GOOS == "windows" && name == "." {
		name = "powershell"
	}
	return shellName(name)
}

// isSetUp reports whether file loads the function for the shell name.
func isSetUp(file, name string) bool {
	b, err := os.ReadFile(file)
	return err == nil && strings.Contains(string(b), "lsgr shell "+name)
}

// setup adds the line to the shell's startup file, once.
func (a *app) setup() error {
	name := loginShell()
	s, ok := shells[name]
	if !ok {
		return core.Fail("no-shell", "name", name)
	}
	file := startupFile(name)
	if file == "" {
		return a.print(a.text.Get("setup-by-hand", "line", s.line) + "\n")
	}
	if isSetUp(file, name) {
		return a.say("setup-already", "file", core.Short(file))
	}
	if err := addLine(file, s.line); err != nil {
		return err
	}
	now := `eval "$(command lsgr shell ` + name + `)"`
	if name == "fish" {
		now = "command lsgr shell fish | source"
	}
	return a.print(a.text.Get("setup-added", "file", core.Short(file), "now", now) + "\n")
}

// addLine puts line at the end of a startup file.
func addLine(file, line string) error {
	failed := func(err error) error {
		return core.Fail("setup-write", "file", core.Short(file), "reason", err.Error())
	}
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return failed(err)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return failed(err)
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return failed(err)
	}
	gap := "\n"
	if len(old) == 0 {
		gap = ""
	} else if !strings.HasSuffix(string(old), "\n") {
		gap = "\n\n"
	}
	_, err = f.WriteString(gap + "# lsgr -i: Enter goes to the folder\n" + line + "\n")
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return failed(err)
	}
	return nil
}

// offer is the startup file the interactive view can set up, and how; "" when
// that is done or cannot be done here.
func offer() (string, func() error) {
	name := loginShell()
	file := startupFile(name)
	if os.Getenv(folderFile) != "" || file == "" || isSetUp(file, name) {
		return "", nil
	}
	return core.Short(file), func() error { return addLine(file, shells[name].line) }
}

// goTo takes the shell to dir, or says how when the function is not there.
func (a *app) goTo(dir string) error {
	if file := os.Getenv(folderFile); file != "" {
		if err := os.WriteFile(file, []byte(dir), 0o600); err == nil {
			return nil
		}
	}
	// Set up, but this terminal was open before that: go on in a new shell,
	// which has the function.
	if name := loginShell(); isSetUp(startupFile(name), name) {
		if err := a.newShell(dir, name); err == nil {
			return nil
		}
	}
	if safe(dir) != dir { // showing it as it is could control the terminal
		return a.say("go-odd-name", "path", core.Short(dir))
	}
	quoted := "'" + strings.ReplaceAll(dir, "'", `'\''`) + "'"
	if runtime.GOOS == "windows" {
		quoted = "'" + strings.ReplaceAll(dir, "'", "''") + "'"
	}
	return a.print("cd " + quoted + "\n" + a.text.Get("go-by-hand") + "\n")
}

// newShell replaces lsgr with a shell in dir. It only returns when it cannot.
func (a *app) newShell(dir, name string) error {
	if runtime.GOOS == "windows" {
		return errors.ErrUnsupported // a program there cannot become another one
	}
	program, err := exec.LookPath(os.Getenv("SHELL"))
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	if err := a.say("new-shell"); err != nil {
		return err
	}
	args := []string{name}
	if name == "bash" && runtime.GOOS == "darwin" {
		args = append(args, "-l") // reads the file of loginFile
	}
	return syscall.Exec(program, args, append(os.Environ(), "PWD="+dir))
}
