package arrowinternal

import (
	"context"
	"log/slog"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Hooks interface {
	OnArrowAdded(
		fn func(
			ctx context.Context,
			ns domain.Namespace,
			arrow domain.Arrow,
		) error,
	) error
	OnArrowUpdated(
		fn func(
			ctx context.Context,
			ns domain.Namespace,
			arrow *domain.Arrow,
		) error,
	) error
	OnArrowRemoved(
		fn func(
			ctx context.Context,
			ns domain.Namespace,
		) error,
	) error
}

type hooks struct {
	mu         sync.RWMutex
	addedFns   []func(ctx context.Context, ns domain.Namespace, arrow domain.Arrow) error
	updatedFns []func(ctx context.Context, ns domain.Namespace, arrow *domain.Arrow) error
	removedFns []func(ctx context.Context, ns domain.Namespace) error
}

func (h *hooks) OnArrowAdded(
	fn func(
		ctx context.Context,
		ns domain.Namespace,
		arrow domain.Arrow,
	) error,
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.addedFns = append(h.addedFns, fn)
	return nil
}

func (h *hooks) OnArrowUpdated(
	fn func(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error,
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.updatedFns = append(h.updatedFns, fn)
	return nil
}

func (h *hooks) OnArrowRemoved(
	fn func(
		ctx context.Context,
		ns domain.Namespace,
	) error,
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removedFns = append(h.removedFns, fn)
	return nil
}

func (h *hooks) runAdded(
	ctx context.Context,
	arrow domain.Arrow,
) {
	for _, fn := range h.addedCallbacks() {
		logFailure(ctx, "OnArrowAdded", arrow.Namespace, fn(ctx, arrow.Namespace, arrow))
	}
}

func (h *hooks) runUpdated(
	ctx context.Context,
	arrow domain.Arrow,
) {
	for _, fn := range h.updatedCallbacks() {
		logFailure(ctx, "OnArrowUpdated", arrow.Namespace, fn(ctx, arrow.Namespace, &arrow))
	}
}

func (h *hooks) runRemoved(
	ctx context.Context,
	ns domain.Namespace,
) {
	for _, fn := range h.removedCallbacks() {
		logFailure(ctx, "OnArrowRemoved", ns, fn(ctx, ns))
	}
}

func logFailure(
	ctx context.Context,
	callback string,
	ns domain.Namespace,
	err error,
) {
	if err == nil {
		return
	}
	slog.ErrorContext(ctx, "arrow callback "+callback+" failed", "ns", ns, "err", err)
}

func (h *hooks) addedCallbacks() []func(
	ctx context.Context,
	ns domain.Namespace,
	arrow domain.Arrow,
) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.addedFns)
}

func (h *hooks) updatedCallbacks() []func(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.updatedFns)
}

func (h *hooks) removedCallbacks() []func(
	ctx context.Context,
	ns domain.Namespace,
) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.removedFns)
}
