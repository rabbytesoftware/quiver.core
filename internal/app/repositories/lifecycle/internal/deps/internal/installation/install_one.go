package installation

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (i *installation) installOneDep(
	ctx context.Context,
	job downloadjob.Job,
	depNs domain.Namespace,
) error {
	err := i.installAwaited(ctx, order.For(job, depNs, nil))
	if err == nil || ctx.Err() != nil {
		return err
	}
	failed := apperrors.NewAffectedArrows(apperrors.ErrDependencyFailed, []domain.Namespace{depNs})
	return fmt.Errorf("%w: %w", failed, err)
}

func (i *installation) installAwaited(
	ctx context.Context,
	wanted domainRuntime.RunOrder,
) error {
	err := i.installOnce(ctx, wanted)
	if errors.Is(err, apperrors.ErrInterrupted) {
		return i.installOnce(ctx, wanted)
	}
	return err
}

func (i *installation) installOnce(
	ctx context.Context,
	wanted domainRuntime.RunOrder,
) error {
	ended, stop, err := i.runtime.ListenEnded(ctx, wanted.Namespace)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", wanted.Namespace, err)
	}
	defer stop()

	begun, err := i.beginInstall(ctx, wanted)
	if errors.Is(err, apperrors.ErrStateViolation) {
		return i.AwaitOther(ctx, wanted.Namespace, ended, err)
	}
	if err != nil || !begun {
		return err
	}
	return i.AwaitEnd(ctx, wanted, ended)
}

func (i *installation) beginInstall(
	ctx context.Context,
	wanted domainRuntime.RunOrder,
) (bool, error) {
	needed, err := order.NeedsInstall(ctx, i.runtime, wanted.Namespace)
	if err != nil || !needed {
		return false, err
	}

	closeBracket, err := i.brackets.Open(ctx, wanted.Namespace)
	if err != nil {
		return false, err
	}
	defer closeBracket()
	needed, err = order.NeedsInstall(ctx, i.runtime, wanted.Namespace)
	if err != nil || !needed {
		return false, err
	}
	return true, i.runtime.BeginInstall(ctx, wanted)
}
