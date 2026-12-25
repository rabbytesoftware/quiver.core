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
	done, holder, busy := r.turns.TakeToUninstall(parent)
	if busy == nil {
		return handOver(done), nil
	}
	if isLeaving(busy) || r.mayWait(ctx, holder) != nil {
		return nil, busy
	}
	return r.awaitTurn, nil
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

func (r *Removal) awaitTurn(
	ctx context.Context,
	parent domain.Namespace,
) (done func(), err error) {
	return r.turns.AwaitToUninstall(ctx, parent, func(ctx context.Context) error { return r.cancelFamily(ctx, parent) })
}

func (r *Removal) cancelFamily(
	ctx context.Context,
	parent domain.Namespace,
) error {
	linked, err := r.kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return fmt.Errorf("remove the extensions of %s: %w", parent, err)
	}
	if _, err := r.removable(ctx, linked, append(slices.Clone(linked), parent), nil); err != nil {
		return err
	}
	if err := r.requireNoneInstalls(ctx, parent, linked, nil); err != nil {
		return err
	}
	return r.askFamily(ctx, parent, linked, nil, r.withdrawingFrom(parent))
}

func (r *Removal) withdrawingFrom(
	parent domain.Namespace,
) RowFn {
	return func(
		ctx context.Context,
		row domain.Namespace,
	) error {
		return r.withdrawFrom(ctx, parent, row)
	}
}

func (r *Removal) withdrawFrom(
	ctx context.Context,
	parent domain.Namespace,
	row domain.Namespace,
) error {
	withdraw := func(ctx context.Context) error { return r.withdraw(ctx, row) }
	if row == parent {
		return withdraw(ctx)
	}
	return r.turns.WithdrawFrom(ctx, parent, row, withdraw)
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
	return r.askFamily(ctx, parent, linked, removed, r.withdrawingFrom(parent))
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
	for _, extension := range linked {
		if err := ask(ctx, extension); err != nil {
			return &RemovalError{refused: extension, removed: removed, cause: err}
		}
	}
	if err := ask(ctx, parent); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	return nil
}
