package deps

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type unneeded struct {
	arrow    Arrow
	runtime  Runtime
	keepers  *keepers
	withdraw WithdrawFn
	besides  domain.Namespace
	isNeeded func(
		ctx context.Context,
		row domain.Namespace,
	) (bool, error)
}

func (u *unneeded) uninstall(
	ctx context.Context,
	row domain.Namespace,
) error {
	free, err := u.isFree(ctx, row)
	if err != nil || !free {
		return err
	}
	return u.beginUninstall(ctx, row)
}

func (u *unneeded) remove(
	ctx context.Context,
	row domain.Namespace,
) error {
	free, err := u.isFree(ctx, row)
	if err != nil || !free {
		return err
	}
	state, err := u.runtime.GetState(ctx, row)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	return u.removeAt(ctx, row, state)
}

func (u *unneeded) removeForGood(
	ctx context.Context,
	row domain.Namespace,
) error {
	free, err := u.isFree(ctx, row)
	if err != nil || !free {
		return err
	}
	state, err := u.runtime.GetState(ctx, row)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if err := u.removeAt(ctx, row, state); err != nil {
		return err
	}
	if state != domain.ArrowStateRunning && state != domain.ArrowStateStopping {
		return nil
	}
	return fmt.Errorf("it is %s and goes once it has ended: %w", state, apperrors.ErrArrowRunning)
}

func (u *unneeded) removeAt(
	ctx context.Context,
	row domain.Namespace,
	state domain.ArrowState,
) error {
	switch state {
	case domain.ArrowStateReady, domain.ArrowStateOutdated:
		return u.beginUninstall(ctx, row)
	case domain.ArrowStateRunning:
		return u.runtime.BeginStop(ctx, row)
	case domain.ArrowStateInstalling,
		domain.ArrowStateUpdating,
		domain.ArrowStateDraining,
		domain.ArrowStateDetached:
		return apperrors.NewStateViolation("remove", string(state))
	case domain.ArrowStateAbsent,
		domain.ArrowStateStopping,
		domain.ArrowStateUninstalling,
		domain.ArrowStateRemoved:
	}
	return nil
}

func (u *unneeded) beginUninstall(
	ctx context.Context,
	row domain.Namespace,
) error {
	if err := u.withdraw(ctx, row); err != nil {
		return fmt.Errorf("withdraw its job: %w", err)
	}
	return u.runtime.BeginUninstall(ctx, row, nil)
}

func (u *unneeded) isFree(
	ctx context.Context,
	row domain.Namespace,
) (bool, error) {
	arrow, err := u.arrow.Get(ctx, row)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get row: %w", err)
	}
	if arrow == nil || arrow.UserInstalled {
		return false, nil
	}
	used, err := u.isUsed(ctx, row)
	return !used, err
}

func (u *unneeded) isUsed(
	ctx context.Context,
	row domain.Namespace,
) (bool, error) {
	needed, err := u.isNeeded(ctx, row)
	if err != nil || needed {
		return needed, err
	}
	return u.isKept(ctx, row)
}

func (u *unneeded) isKept(
	ctx context.Context,
	row domain.Namespace,
) (bool, error) {
	keeping, err := u.keepers.of(ctx, func(name domain.Namespace) bool { return name.Names(row) })
	return slices.ContainsFunc(keeping, func(keeper domain.Namespace) bool { return keeper != u.besides }), err
}
