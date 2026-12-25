package keeping

import (
	"context"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (k *Keeping) WhileNoneLeaves(
	work func() error,
) error {
	k.leaving.Lock()
	defer k.leaving.Unlock()
	return work()
}

func (k *Keeping) RequireGoing(
	ctx context.Context,
	parent domain.Namespace,
) error {
	linked, err := k.Kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return fmt.Errorf("name extensions: %w", err)
	}
	return k.RequireUnneeded(ctx, parent, linked)
}

func (k *Keeping) LeaveWithFamily(
	ctx context.Context,
	parent domain.Namespace,
	leave func(
		ctx context.Context,
	) error,
) error {
	return k.WhileNoneLeaves(func() error {
		if err := k.RequireGoing(ctx, parent); err != nil {
			return err
		}
		return leave(ctx)
	})
}

func (k *Keeping) RequireUnneeded(
	ctx context.Context,
	ns domain.Namespace,
	family []domain.Namespace,
) error {
	dependents, err := k.Dependents(ctx, ns)
	if err != nil {
		return fmt.Errorf("read dependents: %w", err)
	}
	others := slices.DeleteFunc(dependents, func(dependent domain.Namespace) bool { return slices.Contains(family, dependent) })
	if len(others) == 0 {
		return nil
	}
	return apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, others)
}
