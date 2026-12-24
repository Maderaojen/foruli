package tui

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Maderaojen/foruli/internal/ai"
	"github.com/Maderaojen/foruli/internal/core"
	"github.com/Maderaojen/foruli/internal/terminaltest"
)

func TestTheToolEndsWithTheView(t *testing.T) {
	for name, end := range map[string]func(view *os.Process, person *os.File) error{
		"the terminal is closed": func(_ *os.Process, person *os.File) error { return person.Close() },
		"SIGHUP":                 func(view *os.Process, _ *os.File) error { return view.Signal(syscall.SIGHUP) },
		"SIGTERM":                func(view *os.Process, _ *os.File) error { return view.Signal(syscall.SIGTERM) },
	} {
		t.Run(name, func(t *testing.T) {
			parent := core.Real(t.TempDir())
			dir, temporary, started := filepath.Join(parent, "folder"), filepath.Join(parent, "tmp"), filepath.Join(parent, "started")
			for _, d := range []string{filepath.Join(dir, "api"), temporary} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			tool, _ := ai.Own(`"` + os.Args[0] + `"`)
			settings := ai.Settings{Version: 1}
			settings.Choose(tool)
			settings.Allow(dir, tool)
			if err := settings.Save(filepath.Join(parent, "ai.toml")); err != nil {
				t.Fatal(err)
			}

			person, program := terminaltest.Open(t)
			defer person.Close()
			view := exec.Command(os.Args[0], "view", dir)
			view.Env = append(os.Environ(), "FAKE_AI=hang", "FAKE_AI_STARTED="+started, "TMPDIR="+temporary, "TERM=screen")
			view.Stdin, view.Stdout, view.Stderr = program, program, program
			view.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
			if err := view.Start(); err != nil {
				t.Fatal(err)
			}
			defer view.Process.Kill()
			program.Close()
			shown := ""
			_ = person.SetReadDeadline(time.Now().Add(20 * time.Second))
			for b := make([]byte, 4096); !strings.Contains(shown, "Group them"); {
				n, err := person.Read(b)
				if err != nil {
					t.Fatalf("%v after %q", err, shown)
				}
				shown += string(b[:n])
			}
			_ = person.SetReadDeadline(time.Time{})
			go io.Copy(io.Discard, person)
			_, _ = person.WriteString("\r")

			eventually(t, "the tool did not start", func() bool { _, err := os.Stat(started); return err == nil })
			pid, err := strconv.Atoi(saved(t, started))
			if err != nil {
				t.Fatal(err)
			}
			defer syscall.Kill(pid, syscall.SIGKILL)
			if err := end(view.Process, person); err != nil {
				t.Fatal(err)
			}
			_ = view.Wait()
			eventually(t, "the tool went on alone", func() bool { return syscall.Kill(pid, 0) == syscall.ESRCH })
			if left, _ := os.ReadDir(temporary); len(left) > 0 {
				t.Errorf("%s was left", left[0].Name())
			}
		})
	}
}
