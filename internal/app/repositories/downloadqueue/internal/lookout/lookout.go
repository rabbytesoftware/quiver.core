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
	looks   sync.WaitGroup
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
	if !l.wakes() {
		return
	}
	defer l.looks.Done()
	if l.look() {
		l.Begin()
	}
}

func (l *lookout) wakes() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cancel = nil
	if l.stopped {
		return false
	}
	l.looks.Add(1)
	return true
}

func (l *lookout) Stop() {
	l.halt()
	l.looks.Wait()
}

func (l *lookout) halt() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopped = true
	if l.cancel != nil {
		l.cancel()
	}
}
