package argparse

import (
	"os"
	"syscall"
	"unsafe"
)

// TermWidth returns the width of the terminal attached to stdout, or 0.
func TermWidth() int {
	var ws struct{ Row, Col, X, Y uint16 }
	for _, fd := range []uintptr{os.Stdout.Fd(), os.Stderr.Fd()} {
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
		if e == 0 && ws.Col > 0 {
			return int(ws.Col)
		}
	}
	return 0
}

// IsTTY reports whether stdout is a terminal.
func IsTTY() bool {
	var ws struct{ Row, Col, X, Y uint16 }
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, os.Stdout.Fd(), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	return e == 0
}
