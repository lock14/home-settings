//go:build darwin

package preview

import (
	"errors"
	"syscall"
	"time"
)

// PipeHangupWatcher detects write-end peer closure on pipes/FIFOs/sockets using kqueue.
type PipeHangupWatcher struct {
	kq     int
	closed bool
}

// NewPipeHangupWatcher registers fd for peer hangup/error notifications.
func NewPipeHangupWatcher(fd int, checkStat bool) *PipeHangupWatcher {
	w := &PipeHangupWatcher{kq: -1}
	if fd < 0 {
		return w
	}
	if checkStat {
		var st syscall.Stat_t
		if err := syscall.Fstat(fd, &st); err != nil {
			w.closed = true
			return w
		}
		ft := st.Mode & syscall.S_IFMT
		if ft != syscall.S_IFIFO && ft != syscall.S_IFSOCK {
			return w
		}
	}
	kq, err := syscall.Kqueue()
	if err != nil {
		return w
	}
	syscall.CloseOnExec(kq)
	change := []syscall.Kevent_t{{
		Ident:  uint64(fd),
		Filter: syscall.EVFILT_WRITE,
		Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
	}}
	var events [1]syscall.Kevent_t
	zero := syscall.Timespec{}
	n, err := syscall.Kevent(kq, change, events[:], &zero)
	if err != nil {
		_ = syscall.Close(kq)
		return w
	}
	for i := 0; i < n; i++ {
		ev := events[i]
		if ev.Flags&syscall.EV_ERROR != 0 {
			_ = syscall.Close(kq)
			if syscall.Errno(ev.Data) == syscall.EPIPE || syscall.Errno(ev.Data) == syscall.EBADF {
				w.closed = true
			}
			return w
		}
		if ev.Flags&syscall.EV_EOF != 0 {
			_ = syscall.Close(kq)
			w.closed = true
			return w
		}
	}
	w.kq = kq
	return w
}

// IsClosed polls non-blockingly and reports whether the read end has closed.
func (w *PipeHangupWatcher) IsClosed() bool {
	if w.closed {
		return true
	}
	if w.kq < 0 {
		return false
	}
	var events [1]syscall.Kevent_t
	zero := syscall.Timespec{}
	n, err := syscall.Kevent(w.kq, nil, events[:], &zero)
	if err != nil {
		if errors.Is(err, syscall.EINTR) {
			return false
		}
		w.closed = true
		return true
	}
	for i := 0; i < n; i++ {
		if events[i].Flags&(syscall.EV_EOF|syscall.EV_ERROR) != 0 {
			w.closed = true
			return true
		}
	}
	return false
}

// WaitClosed blocks up to timeout, returning true immediately if the read end closes.
func (w *PipeHangupWatcher) WaitClosed(timeout time.Duration) bool {
	if w.closed {
		return true
	}
	if timeout <= 0 {
		return w.IsClosed()
	}
	if w.kq < 0 {
		time.Sleep(timeout)
		return false
	}
	start := time.Now()
	ts := syscall.NsecToTimespec(timeout.Nanoseconds())
	var events [1]syscall.Kevent_t
	n, err := syscall.Kevent(w.kq, nil, events[:], &ts)
	if err != nil {
		if errors.Is(err, syscall.EINTR) {
			return false
		}
		w.closed = true
		return true
	}
	for i := 0; i < n; i++ {
		if events[i].Flags&(syscall.EV_EOF|syscall.EV_ERROR) != 0 {
			w.closed = true
			return true
		}
	}
	if rem := timeout - time.Since(start); rem > 2*time.Millisecond {
		time.Sleep(rem)
	}
	return w.IsClosed()
}

// Close releases the underlying kqueue file descriptor.
func (w *PipeHangupWatcher) Close() {
	if w.kq >= 0 {
		_ = syscall.Close(w.kq)
		w.kq = -1
	}
}

func waitFDWritable(fd int, timeout time.Duration) {
	kq, err := syscall.Kqueue()
	if err != nil {
		time.Sleep(timeout)
		return
	}
	syscall.CloseOnExec(kq)
	defer func() { _ = syscall.Close(kq) }()
	change := []syscall.Kevent_t{{
		Ident:  uint64(fd),
		Filter: syscall.EVFILT_WRITE,
		Flags:  syscall.EV_ADD | syscall.EV_ONESHOT,
	}}
	var events [1]syscall.Kevent_t
	ts := syscall.NsecToTimespec(timeout.Nanoseconds())
	_, _ = syscall.Kevent(kq, change, events[:], &ts)
}
