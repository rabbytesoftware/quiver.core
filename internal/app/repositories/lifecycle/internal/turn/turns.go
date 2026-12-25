package turn

import (
	"context"
	"fmt"
	"sync"
)

type Turns struct {
	mu    sync.Mutex
	turns map[string]*turn
}

func New() *Turns {
	return &Turns{turns: map[string]*turn{}}
}

func (t *Turns) Take(
	ctx context.Context,
	jobID string,
	work func() error,
) error {
	held := t.share(jobID)
	defer t.leave(jobID)
	select {
	case held <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("wait for the turn of %s: %w", jobID, context.Cause(ctx))
	}
	defer func() { <-held }()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return work()
}

func (t *Turns) share(
	jobID string,
) chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.turns[jobID] == nil {
		t.turns[jobID] = &turn{held: make(chan struct{}, 1)}
	}
	t.turns[jobID].shared++
	return t.turns[jobID].held
}

func (t *Turns) leave(
	jobID string,
) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.turns[jobID].shared--
	if t.turns[jobID].shared == 0 {
		delete(t.turns, jobID)
	}
}
