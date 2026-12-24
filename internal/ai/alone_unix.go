//go:build !windows

package ai

import (
	"os/exec"
	"syscall"
)

// alone gives cmd a session of its own: it cannot draw over the view, and what
// it started ends with it.
func alone(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
