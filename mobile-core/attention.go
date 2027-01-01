package session

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Protected by TurnAttention.mu. A wake is a hint, never a copy of an update.
// A hidden transition (two overlapping turns, for example) must also invalidate
// the previous run's right to continue, even if the public event stays running.
type mobileProgress struct {
	run         uint64
	steps       int64
	read, write *os.File
	writer      int
	closed      bool
}

func (p *mobileProgress) changed() {
	p.run++
	p.steps = 0
	p.signal()
}

func (p *mobileProgress) signal() {
	if p.write == nil {
		return
	}
	for {
		_, err := unix.Write(p.writer, []byte{1})
		if errors.Is(err, unix.EINTR) {
			continue
		}
		// A full pipe already has a wake queued. Other errors force EOF and
		// let the host fall back to polling instead of trusting a dead source.
		if err != nil && !errors.Is(err, unix.EAGAIN) {
			p.release()
		}
		return
	}
}

func (p *mobileProgress) release() {
	if p.write != nil {
		p.write.Close()
		p.read.Close()
		p.read, p.write = nil, nil
	}
}

// WatchMobileStatus replaces the one process-local observer. Retain the read
// end so a host closing its duplicate cannot raise SIGPIPE on an engine thread.
func (a *TurnAttention) WatchMobileStatus() (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := &a.mobile
	if p.closed {
		return 0, os.ErrClosed
	}
	r, w, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	read, write := r.Fd(), w.Fd()
	if err = unix.SetNonblock(int(read), true); err == nil {
		err = unix.SetNonblock(int(write), true)
	}
	var fd int
	if err == nil {
		fd, err = unix.FcntlInt(read, unix.F_DUPFD_CLOEXEC, 3)
	}
	if err != nil {
		r.Close()
		w.Close()
		return 0, err
	}
	p.release()
	p.read, p.write, p.writer = r, w, int(write)
	return fd, nil
}

func (a *TurnAttention) CloseMobileWatch() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.mobile.closed = true
	a.mobile.release()
}

func (a *TurnAttention) MobileConsentChanged() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.mobile.changed()
}

func (a *TurnAttention) MobileStep() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.turns == 1 && a.state.Event == "running" {
		a.mobile.steps++
		a.mobile.signal()
	}
}

func (a *TurnAttention) MobileSnapshot() (AttentionSnapshot, uint64, int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state
	if s.Event == "" {
		s.Event = "idle"
	}
	if a.turns != 1 || s.Event != "running" {
		return s, 0, 0
	}
	return s, a.mobile.run, a.mobile.steps
}
