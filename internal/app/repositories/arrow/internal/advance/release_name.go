package advance

import (
	"context"
	"errors"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func ReleaseName(
	ctx context.Context,
	rowsOf func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error),
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
) error {
	rows, err := rowsOf(ctx, ns)
	if err != nil {
		return fmt.Errorf("release the name %s: %w", ns, err)
	}
	for _, row := range rows {
		if err := forgetSwitch(ctx, axArrow, row.Namespace, ns); err != nil {
			return fmt.Errorf("release the name %s: %w", ns, err)
		}
	}
	return nil
}

func forgetSwitch(
	ctx context.Context,
	axArrow asynx.Asynx[domain.Arrow],
	row domain.Namespace,
	from domain.Namespace,
) error {
	switched, err := axArrow.Get(ctx, row.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return nil
	}
	if err != nil || switched.SwitchedFrom != from {
		return err
	}
	_, err = axArrow.SendWait(ctx, arrowcmds.ForgetSwitch{Namespace: row})
	return err
}
