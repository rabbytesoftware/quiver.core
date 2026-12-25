package advance

import (
	"context"
	"errors"
	"fmt"
	"strings"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (a *advancer) Retarget(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	release models.Release,
) error {
	if err := a.retarget(ctx, from, to, release); err != nil {
		return fmt.Errorf("retarget %s to %s: %w", from, to, err)
	}
	return nil
}

func (a *advancer) retarget(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	release models.Release,
) error {
	isRelease := release.Target.Ref != "" && release.Target.Commit != ""
	if !isRelease || !isSwitch(from, to) || !isSettled(to, release.SelectorKind) {
		return apperrors.ErrInvalidNamespace
	}
	isDone, err := a.isSwitched(ctx, from, to, release.Target)
	if err != nil || isDone {
		return err
	}
	previous, err := a.axArrow.Get(ctx, from.String())
	if err != nil {
		return apperrors.FromRead(err)
	}
	next, err := a.store.ResolveRelease(ctx, to, release)
	if err != nil {
		return err
	}
	if err := a.ReleaseName(ctx, to); err != nil {
		return err
	}
	_, err = a.axArrow.SendWait(ctx, arrowcmds.Retarget{Previous: previous, Next: *next})
	if isRefused(err) {
		return apperrors.ErrAlreadyExists
	}
	return err
}

func isSwitch(
	from domain.Namespace,
	to domain.Namespace,
) bool {
	return from != to && from.BareNamespace() == to.BareNamespace()
}

func isSettled(
	name domain.Namespace,
	kind domain.SelectorKind,
) bool {
	return kind != domain.SelectorCommit || name.Ref() == strings.ToLower(name.Ref())
}

func (a *advancer) isSwitched(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	target domain.Available,
) (bool, error) {
	existing, err := a.axArrow.Get(ctx, to.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !isRetargeted(existing, from, target) {
		return false, apperrors.ErrAlreadyExists
	}
	return true, nil
}

func isRetargeted(
	row domain.Arrow,
	from domain.Namespace,
	target domain.Available,
) bool {
	return row.SwitchedFrom == from &&
		row.Resolved.Ref == target.Ref &&
		strings.EqualFold(row.Resolved.Commit, target.Commit)
}

func isRefused(
	err error,
) bool {
	return errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed)
}
