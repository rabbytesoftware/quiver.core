package retarget

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (w *world) Compare(
	_ domainRuntime.DepSyncInfo,
	_ *domain.Arrow,
	_ *domain.Arrow,
) (added, retired []domain.Namespace, err error) {
	return w.added, w.retired, w.failing["compare"]
}

func (w *world) Retire(
	_ context.Context,
	owner domain.Namespace,
	names []domain.Namespace,
	_ []domain.Namespace,
) ([]domain.Namespace, error) {
	err := w.call("retire for " + owner.Ref())
	if err == nil {
		w.installs = slices.DeleteFunc(w.installs, func(ns domain.Namespace) bool {
			return slices.Contains(names, ns) && !slices.Contains(w.cannotGo, ns)
		})
	}
	return w.cannotGo, err
}
