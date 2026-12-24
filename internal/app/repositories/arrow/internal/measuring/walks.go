package measuring

import (
	"context"
	"errors"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

var errStopped = errors.New("measuring has stopped")

type walks struct {
	folders Folders
	running shutdown.Group
	mu      sync.Mutex
	shared  map[domain.Namespace]*walk
}

func newWalks(
	folders Folders,
) *walks {
	return &walks{
		folders: folders,
		running: shutdown.NewGroup(),
		shared:  make(map[domain.Namespace]*walk),
	}
}

func (w *walks) measureShared(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	joined, err := w.join(ctx, ns)
	if err != nil {
		return diskusage.Usage{}, err
	}
	defer w.leave(ns, joined)

	select {
	case <-joined.ended:
		return joined.usage, joined.err
	case <-ctx.Done():
		return diskusage.Usage{}, ctx.Err()
	}
}

func (w *walks) measureAnew(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	own := &walk{ended: make(chan struct{})}
	started := w.running.Go(ctx, func(ctx context.Context) {
		defer close(own.ended)
		own.usage, own.err = w.folders.Usage(ctx, ns)
	})
	if !started {
		return diskusage.Usage{}, errStopped
	}
	<-own.ended
	return own.usage, own.err
}

func (w *walks) join(
	ctx context.Context,
	ns domain.Namespace,
) (*walk, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if running, ok := w.shared[ns]; ok {
		running.waiting++
		return running, nil
	}
	return w.start(ctx, ns)
}

func (w *walks) start(
	ctx context.Context,
	ns domain.Namespace,
) (*walk, error) {
	walkCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	begun := &walk{waiting: 1, cancel: cancel, ended: make(chan struct{})}
	started := w.running.Go(walkCtx, func(ctx context.Context) {
		begun.usage, begun.err = w.folders.Usage(ctx, ns)
		w.end(ns, begun)
	})
	if !started {
		cancel()
		return nil, errStopped
	}
	w.shared[ns] = begun
	return begun, nil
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
	if w.shared[ns] == gone {
		delete(w.shared, ns)
	}
}

func (w *walks) stop(
	ctx context.Context,
) error {
	return w.running.Stop(ctx)
}
