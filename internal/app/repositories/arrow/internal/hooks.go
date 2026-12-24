package arrowinternal

import (
	"context"
	"log/slog"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Hooks struct {
	mu         sync.RWMutex
	addedFns   []func(ctx context.Context, ns domain.Namespace, arrow domain.Arrow) error
	updatedFns []func(ctx context.Context, ns domain.Namespace, arrow *domain.Arrow) error
	removedFns []func(ctx context.Context, ns domain.Namespace) error
}

func (h *Hooks) OnArrowAdded(
	fn func(ctx context.Context, ns domain.Namespace, arrow domain.Arrow) error,
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.addedFns = append(h.addedFns, fn)
	return nil
}

func (h *Hooks) OnArrowUpdated(
	fn func(ctx context.Context, ns domain.Namespace, arrow *domain.Arrow) error,
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.updatedFns = append(h.updatedFns, fn)
	return nil
}

func (h *Hooks) OnArrowRemoved(
	fn func(ctx context.Context, ns domain.Namespace) error,
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removedFns = append(h.removedFns, fn)
	return nil
}

func (h *Hooks) runAdded(
	ctx context.Context,
	arrow domain.Arrow,
) {
	for _, fn := range h.addedCallbacks() {
		if err := fn(ctx, arrow.Namespace, arrow); err != nil {
			slog.ErrorContext(ctx, "arrow callback OnArrowAdded failed",
				"ns", arrow.Namespace, "err", err)
		}
	}
}

func (h *Hooks) runUpdated(
	ctx context.Context,
	arrow domain.Arrow,
) {
	for _, fn := range h.updatedCallbacks() {
		if err := fn(ctx, arrow.Namespace, &arrow); err != nil {
			slog.ErrorContext(ctx, "arrow callback OnArrowUpdated failed",
				"ns", arrow.Namespace, "err", err)
		}
	}
}

func (h *Hooks) runRemoved(
	ctx context.Context,
	ns domain.Namespace,
) {
	for _, fn := range h.removedCallbacks() {
		if err := fn(ctx, ns); err != nil {
			slog.ErrorContext(ctx, "arrow callback OnArrowRemoved failed",
				"ns", ns, "err", err)
		}
	}
}

func (h *Hooks) addedCallbacks() []func(
	ctx context.Context,
	ns domain.Namespace,
	arrow domain.Arrow,
) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.addedFns)
}

func (h *Hooks) updatedCallbacks() []func(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.updatedFns)
}

func (h *Hooks) removedCallbacks() []func(
	ctx context.Context,
	ns domain.Namespace,
) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.removedFns)
}
