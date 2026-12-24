package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func handOver(
	things map[domain.Namespace]string,
	from domain.Namespace,
	to domain.Namespace,
) {
	thing, isThere := things[from]
	if !isThere {
		return
	}
	delete(things, from)
	things[to] = thing
}

func (w *world) Rehome(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
	_ func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	if err := w.call("folder"); err != nil {
		return err
	}
	handOver(w.folders, from, to)
	w.moved = map[domain.Namespace]domain.Namespace{to: from}
	return nil
}

func (w *world) MovedFolders() (map[domain.Namespace]domain.Namespace, error) {
	return w.moved, nil
}
