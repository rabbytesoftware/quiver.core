package removal

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (r *Removal) turnOf(
	ctx context.Context,
	parent domain.Namespace,
) (take TakeFn, err error) {
	linked, err := r.kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("read the extensions of %s: %w", parent, err)
	}
	done, holder, busy := r.turns.TakeToUninstall(parent, linked)
	if busy == nil {
		return handOver(done), nil
	}
	if isLeaving(busy) || r.mayWait(ctx, holder) != nil {
		return nil, busy
	}
	return r.takingFrom(holder), nil
}

func handOver(
	done func(),
) TakeFn {
	return func(
		context.Context,
		domain.Namespace,
	) (func(), error) {
		return done, nil
	}
}

func isLeaving(
	busy error,
) bool {
	held, ok := errors.AsType[*apperrors.FamilyBusyError](busy)
	return ok && held.IsLeaving()
}

func (r *Removal) takingFrom(
	holder domain.Namespace,
) TakeFn {
	return func(
		ctx context.Context,
		parent domain.Namespace,
	) (func(), error) {
		return r.takeFrom(ctx, parent, holder)
	}
}

func (r *Removal) takeFrom(
	ctx context.Context,
	parent domain.Namespace,
	holder domain.Namespace,
) (done func(), err error) {
	linked, err := r.kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("remove the extensions of %s: %w", parent, err)
	}
	return r.turns.AwaitToUninstall(ctx, parent, linked, func(ctx context.Context) error {
		return r.cancelFamily(ctx, parent, linked, holder)
	})
}

func (r *Removal) cancelFamily(
	ctx context.Context,
	parent domain.Namespace,
	linked []domain.Namespace,
	holder domain.Namespace,
) error {
	if _, err := r.removable(ctx, linked, append(slices.Clone(linked), parent), nil); err != nil {
		return err
	}
	if err := r.requireNoneInstalls(ctx, parent, linked, nil); err != nil {
		return err
	}
	if err := r.withdraw(ctx, holder); err != nil {
		return fmt.Errorf("uninstall: cancel the job of %s: %w", holder, err)
	}
	return r.cancelJobs(ctx, parent, linked, nil)
}

func (r *Removal) cancelJobs(
	ctx context.Context,
	parent domain.Namespace,
	linked []domain.Namespace,
	removed []domain.Namespace,
) error {
	if err := r.requireNoneInstalls(ctx, parent, linked, removed); err != nil {
		return err
	}
	return r.askFamily(ctx, parent, linked, removed, r.withdraw)
}

func (r *Removal) requireNoneInstalls(
	ctx context.Context,
	parent domain.Namespace,
	linked []domain.Namespace,
	removed []domain.Namespace,
) error {
	return r.askFamily(ctx, parent, linked, removed, r.mayWait)
}

func (r *Removal) askFamily(
	ctx context.Context,
	parent domain.Namespace,
	linked []domain.Namespace,
	removed []domain.Namespace,
	ask RowFn,
) error {
	if err := ask(ctx, parent); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	for _, extension := range linked {
		if err := ask(ctx, extension); err != nil {
			return &RemovalError{refused: extension, removed: removed, cause: err}
		}
	}
	return nil
}
