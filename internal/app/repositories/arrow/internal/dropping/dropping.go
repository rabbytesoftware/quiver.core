package dropping

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dropping struct {
	versions Versions
	axArrow  asynx.Asynx[domain.Arrow]
	platform domain.OS
}

func New(
	versions Versions,
	axArrow asynx.Asynx[domain.Arrow],
	platform domain.OS,
) *Dropping {
	return &Dropping{versions: versions, axArrow: axArrow, platform: platform}
}

func (d *Dropping) MarkDropped(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row, err := d.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("mark %s as dropped: %w", ns, apperrors.FromRead(err))
	}
	if row.UserInstalled || row.Dropped {
		return nil
	}
	_, err = d.axArrow.SendWait(ctx, arrowcmds.MarkDropped{Namespace: ns})
	return refusal("dropped", ns, err)
}

func (d *Dropping) MarkNeeded(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row, err := d.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("mark %s as needed: %w", ns, apperrors.FromRead(err))
	}
	if !row.Dropped {
		return nil
	}
	_, err = d.axArrow.Send(ctx, arrowcmds.MarkNeeded{Namespace: ns})
	return refusal("needed", ns, err)
}

func refusal(
	mark string,
	ns domain.Namespace,
	err error,
) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		err = apperrors.ErrStateViolation
	}
	return fmt.Errorf("mark %s as %s: %w", ns, mark, err)
}

func (d *Dropping) KeepNamed(
	ctx context.Context,
	arrow domain.Arrow,
) error {
	target := arrow.Targets[d.platform]
	failures := []error{}
	for _, edge := range slices.Concat(target.Tools, target.Services) {
		failures = append(failures, d.keepVersions(ctx, edge.Namespace))
	}
	return errors.Join(failures...)
}

func (d *Dropping) keepVersions(
	ctx context.Context,
	named domain.Namespace,
) error {
	rows, err := d.versions.Versions(ctx, named.BareNamespace())
	if err != nil {
		return fmt.Errorf("read the versions of %s: %w", named, err)
	}
	failures := []error{}
	for _, row := range rows {
		if !row.Dropped {
			continue
		}
		failures = append(failures, unlessGone(d.MarkNeeded(ctx, row.Namespace)))
	}
	return errors.Join(failures...)
}

func unlessGone(
	err error,
) error {
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	return err
}
