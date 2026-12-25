package advance

import (
	"context"
	"errors"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (a *advancer) ReleaseName(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rows, err := a.store.ListRepository(ctx, ns)
	if err != nil {
		return fmt.Errorf("release the name %s: %w", ns, err)
	}
	for _, row := range rows {
		if err := a.forgetSwitch(ctx, row.Namespace, ns); err != nil {
			return fmt.Errorf("release the name %s: %w", ns, err)
		}
	}
	return nil
}

func (a *advancer) forgetSwitch(
	ctx context.Context,
	row domain.Namespace,
	from domain.Namespace,
) error {
	switched, err := a.axArrow.Get(ctx, row.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return nil
	}
	if err != nil || switched.SwitchedFrom != from {
		return err
	}
	_, err = a.axArrow.SendWait(ctx, arrowcmds.ForgetSwitch{Namespace: row})
	return err
}
