// Package tty provides terminal device inspection, window sizing, raw mode,
// and short-timeout readability polling shared by interactive ide commands.
package tty

import (
	"os"
	"syscall"
	"unsafe"
)

type winsize struct {
	Row uint16
	Col uint16
	X   uint16
	Y   uint16
}

// IsCharTTY reports whether f is open and backed by a character device (TTY).
func IsCharTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// IsStdioTTY reports whether both stdin and stdout are connected to a TTY.
func IsStdioTTY() bool {
	return IsCharTTY(os.Stdin) && IsCharTTY(os.Stdout)
}

// TerminalSize returns (cols, rows) for stdout if connected to a TTY.
func TerminalSize() (int, int) {
	var ws winsize
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		os.Stdout.Fd(),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&ws)),
	)
	if errno == 0 && ws.Col > 0 && ws.Row > 0 {
		return int(ws.Col), int(ws.Row)
	}
	return 0, 0
}
