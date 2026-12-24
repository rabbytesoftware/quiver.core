package installation

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (i *installation) installOneDep(
	ctx context.Context,
	job downloadjob.Job,
	depNs domain.Namespace,
) error {
	err := i.installAwaited(ctx, orderFor(job, depNs, nil))
	if err == nil || ctx.Err() != nil {
		return err
	}
	failed := apperrors.NewAffectedArrows(apperrors.ErrDependencyFailed, []domain.Namespace{depNs})
	return fmt.Errorf("%w: %w", failed, err)
}

func (i *installation) installAwaited(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	ended, stop, err := i.runtime.ListenEnded(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", order.Namespace, err)
	}
	defer stop()

	begun, err := i.beginInstall(ctx, order)
	if errors.Is(err, apperrors.ErrStateViolation) {
		return i.awaitOther(ctx, order.Namespace, ended, err)
	}
	if err != nil || !begun {
		return err
	}
	return i.awaitEnd(ctx, order.Namespace, order.JobID, ended)
}

func (i *installation) beginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (bool, error) {
	needed, err := stateNeedsInstall(ctx, i.runtime, order.Namespace)
	if err != nil || !needed {
		return false, err
	}

	closeBracket, err := i.brackets.Open(ctx, order.Namespace)
	if err != nil {
		return false, err
	}
	defer closeBracket()
	needed, err = stateNeedsInstall(ctx, i.runtime, order.Namespace)
	if err != nil || !needed {
		return false, err
	}
	return true, i.runtime.BeginInstall(context.WithoutCancel(ctx), order)
}
