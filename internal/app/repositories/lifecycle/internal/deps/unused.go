package deps

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type unused struct {
	arrow    Arrow
	runtime  Runtime
	besides  domain.Namespace
	isNeeded func(ctx context.Context, row domain.Namespace) (bool, error)
}

func (u *unused) stop(
	ctx context.Context,
	row domain.Namespace,
) error {
	state, err := u.runtime.GetState(ctx, row)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state != domain.ArrowStateRunning {
		return nil
	}
	used, err := u.isUsed(ctx, row)
	if err != nil || used {
		return err
	}
	return u.runtime.BeginStop(ctx, row)
}

func (u *unused) uninstall(
	ctx context.Context,
	row domain.Namespace,
) error {
	free, err := u.isFree(ctx, row)
	if err != nil || !free {
		return err
	}
	return u.runtime.BeginUninstall(ctx, row, nil)
}

func (u *unused) remove(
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
	switch state {
	case domain.ArrowStateReady, domain.ArrowStateOutdated:
		return u.runtime.BeginUninstall(ctx, row, nil)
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

func (u *unused) isFree(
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

func (u *unused) isUsed(
	ctx context.Context,
	row domain.Namespace,
) (bool, error) {
	needed, err := u.isNeeded(ctx, row)
	if err != nil || needed {
		return needed, err
	}
	return u.isKept(ctx, row)
}

func (u *unused) isKept(
	ctx context.Context,
	row domain.Namespace,
) (bool, error) {
	arrows, err := u.arrow.List(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("list rows: %w", err)
	}
	for _, arrow := range arrows {
		kept, err := u.isKeptByAny(ctx, arrow.Versions, row)
		if err != nil || kept {
			return kept, err
		}
	}
	return false, nil
}

func (u *unused) isKeptByAny(
	ctx context.Context,
	owners []models.VersionView,
	row domain.Namespace,
) (bool, error) {
	for _, owner := range owners {
		kept, err := u.isKeptBy(ctx, owner.Namespace, row)
		if err != nil || kept {
			return kept, err
		}
	}
	return false, nil
}

func (u *unused) isKeptBy(
	ctx context.Context,
	owner domain.Namespace,
	row domain.Namespace,
) (bool, error) {
	if owner == u.besides {
		return false, nil
	}
	rt, err := u.runtime.GetRuntime(ctx, owner)
	if err != nil {
		return false, fmt.Errorf("get runtime of %s: %w", owner, err)
	}
	if rt == nil || !isPresent(rt.State) {
		return false, nil
	}
	return anyNamesRow(pendingOf(rt).KeptDeps, row), nil
}
