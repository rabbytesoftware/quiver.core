package retirement

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Retirement struct {
	runner   Runner
	keeping  Keeping
	removal  Removal
	withdraw WithdrawFn
}

func New(
	runner Runner,
	keeping Keeping,
	removal Removal,
	withdraw WithdrawFn,
) *Retirement {
	return &Retirement{runner: runner, keeping: keeping, removal: removal, withdraw: withdraw}
}

func (r *Retirement) IsWanted(
	ctx context.Context,
	arrow domain.Arrow,
) (bool, error) {
	if arrow.UserInstalled {
		return true, nil
	}
	needed, err := r.keeping.NeedsParent(ctx, arrow.Namespace)
	if err != nil {
		return false, fmt.Errorf("which extensions need %s: %w", arrow.Namespace, err)
	}
	return needed, nil
}

func (r *Retirement) Retire(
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

func (r *Retirement) stopIfItRuns(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
) error {
	if state != domain.ArrowStateRunning {
		return nil
	}
	if err := r.runner.BeginStop(ctx, ns); err != nil {
		return fmt.Errorf("stop %s: %w", ns, err)
	}
	return nil
}

func (r *Retirement) RetireOnceFree(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	if err := r.withdraw(ctx, ns); err != nil {
		return fmt.Errorf("withdraw the job of %s: %w", ns, err)
	}
	leave := func(ctx context.Context) error { return r.runner.BeginUninstall(ctx, ns, nil) }
	if err := r.removal.RetireUnneeded(ctx, ns, isUnneeded, leave); err != nil {
		return fmt.Errorf("uninstall %s: %w", ns, err)
	}
	return nil
}
