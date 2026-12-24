// Package terminaltest gives tests a terminal of their own.
package terminaltest

import (
	"os"
	"strconv"
	"syscall"
	"testing"
	"unsafe"
)

// Open is a new terminal: what the person sees and types at, and the program's side.
func Open(t *testing.T) (person, program *os.File) {
	t.Helper()
	person, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no terminals here")
	}
	var number, unlocked int32
	size := [4]uint16{24, 80}
	raw, err := person.SyscallConn() // Fd would make closing wait for a read
	if err != nil {
		t.Fatal(err)
	}
	for request, value := range map[uintptr]unsafe.Pointer{
		syscall.TIOCGPTN: unsafe.Pointer(&number), syscall.TIOCSPTLCK: unsafe.Pointer(&unlocked), syscall.TIOCSWINSZ: unsafe.Pointer(&size),
	} {
		_ = raw.Control(func(fd uintptr) {
			if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(value)); e != 0 {
				t.Fatal(e)
			}
		})
	}
	program, err = os.OpenFile("/dev/pts/"+strconv.Itoa(int(number)), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	return person, program
}
