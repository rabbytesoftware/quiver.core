package measuring

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

const stopTimeout = 5 * time.Second

var errStopped = errors.New("measuring has stopped")

type walks struct {
	folders Folders
	mu      sync.Mutex
	running map[domain.Namespace]*walk
	stopped bool
	ending  sync.WaitGroup
}

func newWalks(
	folders Folders,
) *walks {
	return &walks{
		folders: folders,
		running: make(map[domain.Namespace]*walk),
	}
}

func (w *walks) measure(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	shared, err := w.join(ctx, ns)
	if err != nil {
		return diskusage.Usage{}, err
	}
	defer w.leave(ns, shared)

	select {
	case <-shared.ended:
		return shared.usage, shared.err
	case <-ctx.Done():
		return diskusage.Usage{}, ctx.Err()
	}
}

func (w *walks) join(
	ctx context.Context,
	ns domain.Namespace,
) (*walk, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.stopped {
		return nil, errStopped
	}
	shared, ok := w.running[ns]
	if !ok {
		shared = w.start(ctx, ns)
	}
	shared.waiting++
	return shared, nil
}

func (w *walks) start(
	ctx context.Context,
	ns domain.Namespace,
) *walk {
	walkCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	started := &walk{cancel: cancel, ended: make(chan struct{})}
	w.running[ns] = started
	w.ending.Add(1)
	go func() {
		defer w.ending.Done()
		started.usage, started.err = w.folders.Usage(walkCtx, ns)
		w.end(ns, started)
	}()
	return started
}

func (w *walks) end(
	ns domain.Namespace,
	ended *walk,
) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.forget(ns, ended)
	close(ended.ended)
}

func (w *walks) leave(
	ns domain.Namespace,
	left *walk,
) {
	w.mu.Lock()
	defer w.mu.Unlock()

	left.waiting--
	if left.waiting > 0 {
		return
	}
	left.cancel()
	w.forget(ns, left)
}

func (w *walks) forget(
	ns domain.Namespace,
	gone *walk,
) {
	if w.running[ns] == gone {
		delete(w.running, ns)
	}
}

func (w *walks) stop(
	ctx context.Context,
) {
	w.cancelAll()

	stopCtx, cancel := context.WithTimeout(ctx, stopTimeout)
	defer cancel()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		w.ending.Wait()
	}()

	select {
	case <-ended:
	case <-stopCtx.Done():
	}
}

func (w *walks) cancelAll() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.stopped = true
	for _, running := range w.running {
		running.cancel()
	}
}
