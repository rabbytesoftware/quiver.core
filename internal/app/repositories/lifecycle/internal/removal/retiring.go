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
	return r.retireBy(ctx, ns, state, func(ctx context.Context) error { return r.RetireOnceFree(ctx, ns, isUnneeded) })
}

func (r *Removal) RetireAtOnce(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	return r.retireBy(ctx, ns, state, func(ctx context.Context) error { return r.retireIfFree(ctx, ns, isUnneeded) })
}

func (r *Removal) retireIfFree(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	return r.withdrawn(ctx, ns, func(ctx context.Context) error { return r.retireNow(ctx, ns, isUnneeded) })
}

func (r *Removal) retireBy(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
	uninstall func(
		ctx context.Context,
	) error,
) error {
	if state == domain.ArrowStateUninstalling {
		return nil
	}
	if state.CanBegin(domain.MethodUninstall) {
		return uninstall(ctx)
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
	return r.withdrawn(ctx, ns, func(ctx context.Context) error { return r.retireUnneeded(ctx, ns, isUnneeded) })
}

func (r *Removal) withdrawn(
	ctx context.Context,
	ns domain.Namespace,
	uninstall func(
		ctx context.Context,
	) error,
) error {
	if err := r.withdraw(ctx, ns); err != nil {
		return fmt.Errorf("withdraw the job of %s: %w", ns, err)
	}
	if err := uninstall(ctx); err != nil {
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
) error {
	err := r.retireNow(ctx, ns, isUnneeded)
	if _, isBusy := errors.AsType[*apperrors.FamilyBusyError](err); !isBusy {
		return err
	}
	isAdmitted := r.running.Go(context.WithoutCancel(ctx), func(ctx context.Context) {
		r.retireLater(ctx, ns, isUnneeded)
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
) error {
	return r.finish(ctx, ns, func(ctx context.Context) error { return r.takeTurn(ctx, ns, isUnneeded) })
}

func (r *Removal) takeTurn(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	done, _, err := r.turns.TakeToUninstall(ns)
	if err != nil {
		return err
	}
	return r.retireInTurn(ctx, ns, done, isUnneeded)
}

func (r *Removal) retireLater(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) {
	done, err := r.turns.AwaitToUninstall(ctx, ns, waitOnly)
	if err == nil {
		err = r.retireInTurn(ctx, ns, done, isUnneeded)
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

func (r *Removal) retireInTurn(
	ctx context.Context,
	ns domain.Namespace,
	done func(),
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	defer done()
	unneeded, err := isUnneeded(ctx)
	if err != nil || !unneeded {
		return err
	}
	return r.uninstaller.BeginUninstall(ctx, ns, nil)
}
