//go:build darwin

package tty

import (
	"syscall"
	"time"
	"unsafe"
)

// TermState holds saved POSIX termios attributes for restoring a TTY.
type TermState struct {
	termios syscall.Termios
}

func getTermios(fd int) (*syscall.Termios, error) {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(fd),
		uintptr(syscall.TIOCGETA),
		uintptr(unsafe.Pointer(&t)),
	)
	if errno != 0 {
		return nil, errno
	}
	return &t, nil
}

func setTermios(fd int, req uintptr, t *syscall.Termios) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(unsafe.Pointer(t)))
	if errno != 0 {
		return errno
	}
	return nil
}

// MakeRaw switches fd into raw mode (matching POSIX cfmakeraw / Python tty.setraw)
// and returns the previous terminal attributes.
func MakeRaw(fd int) (*TermState, error) {
	orig, err := getTermios(fd)
	if err != nil {
		return nil, err
	}
	raw := *orig
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if err := setTermios(fd, syscall.TIOCSETA, &raw); err != nil {
		return nil, err
	}
	return &TermState{termios: *orig}, nil
}

// SetNonCanon disables ICANON, ECHO, and ISIG on fd while preserving output processing.
func SetNonCanon(fd int) (*TermState, error) {
	orig, err := getTermios(fd)
	if err != nil {
		return nil, err
	}
	nc := *orig
	nc.Lflag &^= syscall.ICANON | syscall.ECHO | syscall.ISIG
	nc.Cc[syscall.VMIN] = 1
	nc.Cc[syscall.VTIME] = 0
	if err := setTermios(fd, syscall.TIOCSETA, &nc); err != nil {
		return nil, err
	}
	return &TermState{termios: *orig}, nil
}

// Restore restores previously saved terminal attributes (TCSADRAIN).
func Restore(fd int, state *TermState) error {
	if state == nil {
		return nil
	}
	return setTermios(fd, syscall.TIOCSETAW, &state.termios)
}

// WaitReadable reports whether fd becomes readable within timeout.
func WaitReadable(fd int, timeout time.Duration) bool {
	kq, err := syscall.Kqueue()
	if err != nil {
		return true
	}
	syscall.CloseOnExec(kq)
	defer func() { _ = syscall.Close(kq) }()
	change := []syscall.Kevent_t{{
		Ident:  uint64(fd),
		Filter: syscall.EVFILT_READ,
		Flags:  syscall.EV_ADD | syscall.EV_ONESHOT,
	}}
	var events [1]syscall.Kevent_t
	ts := syscall.NsecToTimespec(timeout.Nanoseconds())
	for {
		n, err := syscall.Kevent(kq, change, events[:], &ts)
		if err == syscall.EINTR {
			continue
		}
		return err == nil && n > 0
	}
}
