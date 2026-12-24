package lookout

import (
	"sync"
	"time"
)

type Lookout interface {
	Begin()
	Stop()
}

type lookout struct {
	every time.Duration
	alarm Alarm
	look  func() (goesOn bool)

	mu      sync.Mutex
	cancel  func() bool
	stopped bool
}

func New(
	every time.Duration,
	alarm Alarm,
	look func() (goesOn bool),
) Lookout {
	return &lookout{every: every, alarm: alarm, look: look}
}

func (l *lookout) Begin() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped || l.cancel != nil {
		return
	}
	l.cancel = l.alarm(l.every, l.ring)
}

func (l *lookout) ring() {
	l.mu.Lock()
	l.cancel = nil
	l.mu.Unlock()
	if l.look() {
		l.Begin()
	}
}

func (l *lookout) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopped = true
	if l.cancel != nil {
		l.cancel()
	}
}
