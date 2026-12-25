package removal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (r *Removal) Retire(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	if state == domain.ArrowStateUninstalling {
		return nil
	}
	if state.CanBegin(domain.MethodUninstall) {
		return r.RetireOnceFree(ctx, ns, isUnneeded)
	}
	if err := r.stopIfItRuns(ctx, ns, state); err != nil {
		return err
	}
	return fmt.Errorf("%s is %s and goes once it has ended: %w", ns, state, apperrors.ErrArrowRunning)
}

func (r *Removal) stopIfItRuns(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
) error {
	if state != domain.ArrowStateRunning {
		return nil
	}
	if err := r.stopper.BeginStop(ctx, ns); err != nil {
		return fmt.Errorf("stop %s: %w", ns, err)
	}
	return nil
}

func (r *Removal) RetireOnceFree(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	if err := r.withdraw(ctx, ns); err != nil {
		return fmt.Errorf("withdraw the job of %s: %w", ns, err)
	}
	leave := func(ctx context.Context) error { return r.uninstaller.BeginUninstall(ctx, ns, nil) }
	if err := r.retireUnneeded(ctx, ns, isUnneeded, leave); err != nil {
		return fmt.Errorf("uninstall %s: %w", ns, err)
	}
	return nil
}

func (r *Removal) retireUnneeded(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
	leave func(
		ctx context.Context,
	) error,
) error {
	err := r.finish(ctx, ns, func(ctx context.Context) error { return r.retireNow(ctx, ns, isUnneeded, leave) })
	if _, isBusy := errors.AsType[*apperrors.FamilyBusyError](err); !isBusy {
		return err
	}
	isAdmitted := r.running.Go(context.WithoutCancel(ctx), func(ctx context.Context) {
		r.retireLater(ctx, ns, isUnneeded, leave)
	})
	if !isAdmitted {
		return fmt.Errorf("retire %s: %w", ns, apperrors.ErrInterrupted)
	}
	return fmt.Errorf("%s goes once its family is free: %w", ns, err)
}

func (r *Removal) retireNow(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
	leave func(
		ctx context.Context,
	) error,
) error {
	done, _, err := r.turns.TakeToUninstall(ns)
	if err != nil {
		return err
	}
	return retireInTurn(ctx, done, isUnneeded, leave)
}

func (r *Removal) retireLater(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
	leave func(
		ctx context.Context,
	) error,
) {
	done, err := r.turns.AwaitToUninstall(ctx, ns, waitOnly)
	if err == nil {
		err = retireInTurn(ctx, done, isUnneeded, leave)
	}
	if err != nil {
		slog.WarnContext(ctx, "retire a dependency: it stays", "ns", ns, "err", err)
	}
}

func waitOnly(
	context.Context,
) error {
	return nil
}

func retireInTurn(
	ctx context.Context,
	done func(),
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
	leave func(
		ctx context.Context,
	) error,
) error {
	defer done()
	unneeded, err := isUnneeded(ctx)
	if err != nil || !unneeded {
		return err
	}
	return leave(ctx)
}
