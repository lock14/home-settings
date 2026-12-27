//go:build linux

package preview

import (
	"errors"
	"math"
	"syscall"
	"time"
)

// PipeHangupWatcher detects write-end peer closure on pipes/FIFOs/sockets using epoll.
type PipeHangupWatcher struct {
	epfd   int
	closed bool
}

// NewPipeHangupWatcher registers fd for peer hangup/error notifications.
func NewPipeHangupWatcher(fd int, checkStat bool) *PipeHangupWatcher {
	w := &PipeHangupWatcher{epfd: -1}
	if fd < 0 || fd > math.MaxInt32 {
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
	epfd, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return w
	}
	ev := syscall.EpollEvent{
		Events: syscall.EPOLLERR | syscall.EPOLLHUP,
		Fd:     int32(fd),
	}
	if err := syscall.EpollCtl(epfd, syscall.EPOLL_CTL_ADD, fd, &ev); err != nil {
		_ = syscall.Close(epfd)
		if errors.Is(err, syscall.EBADF) {
			w.closed = true
		}
		return w
	}
	w.epfd = epfd
	w.IsClosed()
	return w
}

// IsClosed polls non-blockingly and reports whether the read end has closed.
func (w *PipeHangupWatcher) IsClosed() bool {
	if w.closed {
		return true
	}
	if w.epfd < 0 {
		return false
	}
	var events [2]syscall.EpollEvent
	n, err := syscall.EpollWait(w.epfd, events[:], 0)
	if err != nil {
		if errors.Is(err, syscall.EINTR) {
			return false
		}
		w.closed = true
		return true
	}
	for i := 0; i < n; i++ {
		if events[i].Events&(syscall.EPOLLERR|syscall.EPOLLHUP) != 0 {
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
	if w.epfd < 0 {
		time.Sleep(timeout)
		return false
	}
	ms := int(timeout.Milliseconds())
	if ms < 1 {
		ms = 1
	}
	var events [2]syscall.EpollEvent
	n, err := syscall.EpollWait(w.epfd, events[:], ms)
	if err != nil {
		if errors.Is(err, syscall.EINTR) {
			return false
		}
		w.closed = true
		return true
	}
	for i := 0; i < n; i++ {
		if events[i].Events&(syscall.EPOLLERR|syscall.EPOLLHUP) != 0 {
			w.closed = true
			return true
		}
	}
	return false
}

// Close releases the underlying epoll file descriptor.
func (w *PipeHangupWatcher) Close() {
	if w.epfd >= 0 {
		_ = syscall.Close(w.epfd)
		w.epfd = -1
	}
}

func waitFDWritable(fd int, timeout time.Duration) {
	if fd < 0 || fd > math.MaxInt32 {
		time.Sleep(timeout)
		return
	}
	epfd, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		time.Sleep(timeout)
		return
	}
	defer func() { _ = syscall.Close(epfd) }()
	ev := syscall.EpollEvent{Events: syscall.EPOLLOUT, Fd: int32(fd)}
	if err := syscall.EpollCtl(epfd, syscall.EPOLL_CTL_ADD, fd, &ev); err != nil {
		time.Sleep(timeout)
		return
	}
	ms := int(timeout.Milliseconds())
	if ms < 1 {
		ms = 1
	}
	var events [1]syscall.EpollEvent
	_, _ = syscall.EpollWait(epfd, events[:], ms)
}
