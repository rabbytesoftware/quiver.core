package logger

import (
	"errors"
	"io"
	"sync"
)

type tee struct {
	outputs []io.WriteCloser
	mu      sync.Mutex
	closed  bool
}

func (t *tee) Write(
	line []byte,
) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return len(line), nil
	}
	var errs []error
	for _, output := range t.outputs {
		_, err := output.Write(line)
		errs = append(errs, err)
	}
	return len(line), errors.Join(errs...)
}

func (t *tee) Close() error {
	t.end()
	var errs []error
	for _, output := range t.outputs {
		errs = append(errs, output.Close())
	}
	return errors.Join(errs...)
}

func (t *tee) end() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
}
