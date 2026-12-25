package logger

import (
	"io"
	"slices"
	"sync"
	"time"
)

const (
	keptLines     = 256
	closePatience = 200 * time.Millisecond
)

type outlet struct {
	lines   chan []byte
	drained chan struct{}
	mu      sync.Mutex
	closed  bool
}

func newOutlet(
	to io.Writer,
) *outlet {
	o := &outlet{lines: make(chan []byte, keptLines), drained: make(chan struct{})}
	go o.drain(to)
	return o
}

func (o *outlet) Write(
	line []byte,
) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return len(line), nil
	}
	select {
	case o.lines <- slices.Clone(line):
	default:
	}
	return len(line), nil
}

func (o *outlet) Close() error {
	o.end()
	patience := time.NewTimer(closePatience)
	defer patience.Stop()
	select {
	case <-o.drained:
	case <-patience.C:
	}
	return nil
}

func (o *outlet) end() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return
	}
	o.closed = true
	close(o.lines)
}

func (o *outlet) drain(
	to io.Writer,
) {
	defer close(o.drained)
	for line := range o.lines {
		_, _ = to.Write(line)
	}
}
