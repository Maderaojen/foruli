// Package scripts tests the installers: against made-up releases, and against
// what scripts/release.sh built when FORULI_RELEASE names that folder.
package scripts

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// installation is a server with releases and an empty home folder.
type installation struct {
	t          *testing.T
	files      map[string]string // the path under /releases/ -> what is there
	home, path string
	target     string
	env        []string
	server     string
}

func newInstallation(t *testing.T) *installation {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for Linux and macOS")
	}
	home := t.TempDir()
	i := &installation{t: t, files: map[string]string{}, home: home, path: os.Getenv("PATH"), target: filepath.Join(home, ".local", "bin", "lsgr")}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := i.files[strings.TrimPrefix(r.URL.Path, "/releases/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)
	i.server = server.URL + "/releases"
	i.release("latest/download", "2.0.0")
	i.release("download/v1.0.0", "1.0.0")
	return i
}

func fake(version string) string {
	return "#!/bin/sh\n# github.com/Maderaojen/foruli\necho 'Foruli (lsgr) " + version + "'\n"
}

func assets() []string {
	return []string{"lsgr-linux-amd64", "lsgr-linux-arm64", "lsgr-darwin-amd64", "lsgr-darwin-arm64"}
}

func (i *installation) release(where, version string) {
	sums := ""
	for _, name := range assets() {
		// Each is different, so that the wrong one is noticed.
		body := fake(version) + "# " + name + "\n"
		i.files[where+"/"+name] = body
		sums += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(body)), name)
	}
	i.files[where+"/SHA256SUMS"] = sums
}

func script(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// run gives text to sh as the documented line does.
func (i *installation) run(text string) (string, error) {
	cmd := exec.Command("/bin/sh")
	cmd.Dir, cmd.Stdin = i.home, strings.NewReader(text)
	cmd.Env = append([]string{"HOME=" + i.home, "PWD=" + i.home, "PATH=" + i.path, "SHELL=/bin/bash", "FORULI_BASE_URL=" + i.server}, i.env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (i *installation) works(says ...string) {
	i.t.Helper()
	out, err := i.run(script(i.t))
	if err != nil {
		i.t.Fatalf("%v: %s", err, out)
	}
	i.says(out, says...)
	i.tidy()
}

func (i *installation) stops(says ...string) {
	i.t.Helper()
	out, err := i.run(script(i.t))
	if err == nil {
		i.t.Fatalf("it went on: %s", out)
	}
	i.says(out, append(says, "Foruli was not installed: ")...)
	i.tidy()
}

func (i *installation) says(out string, says ...string) {
	i.t.Helper()
	for _, s := range says {
		if !strings.Contains(out, s) {
			i.t.Errorf("does not say %q:\n%s", s, out)
		}
	}
}

func (i *installation) tidy() {
	i.t.Helper()
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(i.target), ".foruli*"))
	if len(left) > 0 {
		i.t.Errorf("left behind: %v", left)
	}
}

func (i *installation) version() string {
	i.t.Helper()
	out, err := exec.Command(i.target, "--version").Output()
	if err != nil {
		i.t.Fatal(err)
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "Foruli (lsgr) ")
}

// put writes a file and the folders it is in.
func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func holds(t *testing.T, file, want string) {
	t.Helper()
	if got, err := os.ReadFile(file); err != nil || string(got) != want {
		t.Errorf("%s has %q, %v", file, got, err)
	}
}

func TestInstallsThenUpdates(t *testing.T) {
	i := newInstallation(t)
	i.env = []string{"FORULI_VERSION=1.0.0"}
	startup := "~/.bashrc"
	if runtime.GOOS == "darwin" {
		startup = "~/.bash_profile"
	}
	i.works("Installed Foruli (lsgr) 1.0.0: "+i.target, "not on your PATH", startup, `export PATH="`+filepath.Dir(i.target)+`:$PATH"`, "Next: ")
	if v := i.version(); v != "1.0.0" {
		t.Error(v)
	}
	if left, _ := os.ReadDir(i.home); len(left) != 1 {
		t.Errorf("more than .local in the home folder: %v", left)
	}
	i.env = nil
	i.works("Updated Foruli (lsgr) 2.0.0")
	if v := i.version(); v != "2.0.0" {
		t.Error(v)
	}
}

func TestSaysNothingAboutPathWhenItIsThere(t *testing.T) {
	i := newInstallation(t)
	i.path = filepath.Dir(i.target) + ":" + i.path
	if out, err := i.run(script(t)); err != nil || strings.Contains(out, "PATH") {
		t.Errorf("%v: %s", err, out)
	}
}

func TestSaysWhenAnotherLsgrIsFoundFirst(t *testing.T) {
	i := newInstallation(t)
	other := filepath.Join(i.home, "go", "bin", "lsgr")
	put(t, other, fake("0.9.0"))
	i.path = filepath.Dir(other) + ":" + filepath.Dir(i.target) + ":" + i.path
	i.works("another lsgr first: " + other)
}

func TestInstallsToAnotherFolder(t *testing.T) {
	i := newInstallation(t)
	i.target = filepath.Join(i.home, "my programs", "lsgr")
	i.env = []string{"FORULI_BIN_DIR=my programs"}
	i.works(i.target)
	if v := i.version(); v != "2.0.0" {
		t.Error(v)
	}
}

func TestStopsWhenTheDownloadIsNotWhatItShouldBe(t *testing.T) {
	for name, c := range map[string]struct {
		break_ func(files map[string]string)
		says   string
	}{
		"another checksum": {func(files map[string]string) {
			for _, a := range assets() {
				files["latest/download/"+a] += "# changed\n"
			}
		}, "checksum of the download is wrong"},
		"not in the list": {func(files map[string]string) {
			files["latest/download/SHA256SUMS"] = strings.ReplaceAll(files["latest/download/SHA256SUMS"], "lsgr-", "other-")
		}, "SHA256SUMS does not list lsgr-"},
		"no list":    {func(files map[string]string) { delete(files, "latest/download/SHA256SUMS") }, "could not be downloaded"},
		"no release": {func(files map[string]string) { clear(files) }, "could not be downloaded"},
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstallation(t)
			c.break_(i.files)
			old := fake("1.0.0")
			put(t, i.target, old)
			i.stops(c.says)
			holds(t, i.target, old)
		})
	}
}

func TestReplacesOnlyItsOwnProgram(t *testing.T) {
	t.Run("another program", func(t *testing.T) {
		i := newInstallation(t)
		put(t, i.target, "#!/bin/sh\necho something else\n")
		i.stops("is not Foruli", "FORULI_BIN_DIR")
		holds(t, i.target, "#!/bin/sh\necho something else\n")
	})
	t.Run("a folder", func(t *testing.T) {
		i := newInstallation(t)
		put(t, filepath.Join(i.target, "file"), "x")
		i.stops("is not Foruli")
		holds(t, filepath.Join(i.target, "file"), "x")
	})
	for name, there := range map[string]bool{"a link": true, "a link to nothing": false} {
		t.Run(name, func(t *testing.T) {
			i := newInstallation(t)
			managed := filepath.Join(i.home, "managed")
			if there {
				put(t, managed, fake("1.0.0"))
			}
			if err := os.MkdirAll(filepath.Dir(i.target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(managed, i.target); err != nil {
				t.Fatal(err)
			}
			i.stops("is a link", "FORULI_BIN_DIR")
			if to, _ := os.Readlink(i.target); to != managed {
				t.Error("the link was changed")
			}
			if there {
				holds(t, managed, fake("1.0.0"))
			}
		})
	}
}

// commands makes a folder with only these programs, some of them made up.
func (i *installation) commands(real string, made map[string]string) {
	i.t.Helper()
	i.path = i.t.TempDir()
	for _, name := range strings.Fields(real) {
		at, err := exec.LookPath(name)
		if err != nil {
			i.t.Fatal(err)
		}
		if err := os.Symlink(at, filepath.Join(i.path, name)); err != nil {
			i.t.Fatal(err)
		}
	}
	for name, body := range made {
		put(i.t, filepath.Join(i.path, name), "#!/bin/sh\n"+body+"\n")
	}
}

const tools = "awk chmod curl grep mkdir mktemp mv rm "

func uname(system, processor string) map[string]string {
	return map[string]string{
		"uname":  `if [ "$1" = -s ]; then echo ` + system + `; else echo ` + processor + `; fi`,
		"sysctl": "exit 1",
		// The names differ between systems; what they do is the real thing.
		"sha256sum": `if [ -x /usr/bin/shasum ]; then exec /usr/bin/shasum -a 256; else exec /usr/bin/sha256sum; fi`,
	}
}

func TestChoosesTheProgramForTheComputer(t *testing.T) {
	for _, c := range []struct{ system, processor, want string }{
		{"Linux", "x86_64", "lsgr-linux-amd64"},
		{"Linux", "aarch64", "lsgr-linux-arm64"},
		{"Darwin", "x86_64", "lsgr-darwin-amd64"},
		{"Darwin", "arm64", "lsgr-darwin-arm64"},
	} {
		i := newInstallation(t)
		i.commands(tools, uname(c.system, c.processor))
		i.works("Downloading " + c.want + "\n")
		holds(t, i.target, i.files["latest/download/"+c.want])
	}
	i := newInstallation(t)
	translated := uname("Darwin", "x86_64")
	translated["sysctl"] = "echo 1"
	i.commands(tools, translated)
	i.works("Downloading lsgr-darwin-arm64\n")
}

func TestStopsOnAComputerItCannotServe(t *testing.T) {
	for _, c := range []struct{ system, processor, says string }{
		{"FreeBSD", "amd64", "no version for FreeBSD"},
		{"Linux", "riscv64", "no version for riscv64"},
		{"MINGW64_NT-10.0", "x86_64", "install.ps1 | iex"},
	} {
		i := newInstallation(t)
		i.commands(tools, uname(c.system, c.processor))
		i.stops(c.says)
	}
	i := newInstallation(t)
	without := uname("Linux", "x86_64")
	delete(without, "sha256sum")
	i.commands(tools, without)
	i.stops("sha256sum or shasum")
}

func TestACutOffScriptRunsNothing(t *testing.T) {
	i := newInstallation(t)
	whole := strings.TrimRight(script(t), "\n")
	last := strings.LastIndexByte(whole, '\n') + 1
	var ends []int
	for at, r := range whole {
		if r == '\n' || at > last {
			ends = append(ends, at)
		}
	}
	for _, end := range ends {
		out, _ := i.run(whole[:end])
		if left, _ := os.ReadDir(i.home); len(left) > 0 || strings.Contains(out, "Downloading") {
			t.Fatalf("cut off after %q it ran: %s", whole[max(0, end-40):end], out)
		}
	}
}

// unwrapped is out without spaces and |: PowerShell breaks its errors into lines
// anywhere and draws a border beside them.
func unwrapped(out []byte) string {
	return strings.NewReplacer("|", "", " ", "", "\r", "", "\n", "").Replace(string(out))
}

// TestRealRelease runs the documented line on this computer with the files
// scripts/release.sh made. For machines that are thrown away afterwards: on
// Windows it changes the person's PATH.
func TestRealRelease(t *testing.T) {
	folder := os.Getenv("FORULI_RELEASE")
	if folder == "" {
		t.Skip("FORULI_RELEASE names no folder")
	}
	version, err := os.ReadFile("../VERSION")
	if err != nil {
		t.Fatal(err)
	}
	files := http.StripPrefix("/latest/download/", http.FileServer(http.Dir(folder)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream") // as GitHub does
		files.ServeHTTP(w, r)
	}))
	defer server.Close()

	lines := map[string][]string{"sh": {"sh", "-c", "curl -fsSL " + server.URL + "/latest/download/install.sh | sh"}}
	name := "lsgr"
	if runtime.GOOS == "windows" {
		name = "lsgr.exe"
		line := "irm " + server.URL + "/latest/download/install.ps1 | iex"
		lines = map[string][]string{
			"Windows PowerShell": {"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", line},
			"PowerShell 7":       {"pwsh", "-NoProfile", "-Command", line},
		}
	}
	for shell, line := range lines {
		t.Run(shell, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "bin")
			for _, did := range []string{"Installed", "Updated"} {
				cmd := exec.Command(line[0], line[1:]...)
				cmd.Env = append(os.Environ(), "FORULI_BASE_URL="+server.URL, "FORULI_BIN_DIR="+bin, "NO_COLOR=1")
				out, err := cmd.CombinedOutput()
				t.Logf("%s", out)
				if want := did + " Foruli (lsgr) " + strings.TrimSpace(string(version)); err != nil || !strings.Contains(unwrapped(out), unwrapped([]byte(want))) {
					t.Fatalf("%v, or it does not say %q", err, want)
				}
			}
			if out, err := exec.Command(filepath.Join(bin, name), "--version").CombinedOutput(); err != nil {
				t.Errorf("%v: %s", err, out)
			}
			// Another program with that name stays.
			other := filepath.Join(bin, name)
			if err := os.Remove(other); err != nil { // a program that just ran can still be busy
				t.Fatal(err)
			}
			put(t, other, "something else")
			cmd := exec.Command(line[0], line[1:]...)
			cmd.Env = append(os.Environ(), "FORULI_BASE_URL="+server.URL, "FORULI_BIN_DIR="+bin, "NO_COLOR=1")
			if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(unwrapped(out), "isnotForuli") {
				t.Errorf("%v: %s", err, out)
			}
			holds(t, other, "something else")
		})
	}
}
