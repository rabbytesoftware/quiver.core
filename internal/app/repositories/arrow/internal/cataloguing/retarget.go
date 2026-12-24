package cataloguing

import (
	"context"
	"errors"
	"fmt"
	"strings"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (c *cataloguing) Retarget(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	target domain.Available,
) error {
	if err := c.retarget(ctx, from, to, target); err != nil {
		return fmt.Errorf("retarget %s to %s: %w", from, to, err)
	}
	return nil
}

func (c *cataloguing) retarget(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	target domain.Available,
) error {
	if !isSwitch(from, to) || target.Ref == "" || target.Commit == "" {
		return apperrors.ErrInvalidNamespace
	}

	existing, err := c.axArrow.Get(ctx, to.String())
	if err == nil && isRetargeted(existing, from, target) {
		return nil
	}
	if err == nil {
		return apperrors.ErrAlreadyExists
	}
	if !errors.Is(err, asynxModels.ErrNotFound) {
		return err
	}

	previous, err := c.axArrow.Get(ctx, from.String())
	if err != nil {
		return advance.MapGetErr(err)
	}
	next, err := c.store.ResolveAt(ctx, to, target, c.identityExists)
	if err != nil {
		return advance.MapResolveErr(err)
	}
	_, err = c.axArrow.SendWait(ctx, arrowcmds.Retarget{Previous: previous, Next: *next})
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

func isRetargeted(
	row domain.Arrow,
	from domain.Namespace,
	target domain.Available,
) bool {
	return row.SwitchedFrom == from &&
		row.Resolved.Ref == target.Ref &&
		strings.EqualFold(row.Resolved.Commit, target.Commit)
}
