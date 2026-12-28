package measuring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type Measuring interface {
	MeasureUsage(
		ctx context.Context,
		ns domain.Namespace,
	) (diskusage.Usage, error)
	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
	) error
	StopMeasuring(
		ctx context.Context,
	)
}

type measuring struct {
	rows    Rows
	axArrow asynx.Asynx[domain.Arrow]
	walks   *walks
}

func New(
	rows Rows,
	axArrow asynx.Asynx[domain.Arrow],
	folders Folders,
) Measuring {
	return &measuring{
		rows:    rows,
		axArrow: axArrow,
		walks:   newWalks(folders),
	}
}

func (m *measuring) MeasureUsage(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	row, err := m.installedRow(ctx, ns)
	if err != nil {
		return diskusage.Usage{}, fmt.Errorf("measure usage: %w", err)
	}
	usage, err := m.walks.measureShared(ctx, row)
	if err != nil {
		return diskusage.Usage{}, fmt.Errorf("measure usage %s: %w", row, err)
	}
	return usage, nil
}

func (m *measuring) RecordUsage(
	ctx context.Context,
	ns domain.Namespace,
) error {
	usage, err := m.walks.measureAnew(ctx, ns)
	if err != nil {
		return fmt.Errorf("record usage %s: %w", ns, err)
	}
	_, err = m.axArrow.SendWait(ctx, arrowcmds.RecordUsage{Namespace: ns, Usage: usage})
	if err != nil && !errors.Is(err, asynxModels.ErrValidation) {
		return fmt.Errorf("record usage %s: %w", ns, err)
	}
	return nil
}

func (m *measuring) StopMeasuring(
	ctx context.Context,
) {
	if err := m.walks.stop(ctx); err != nil {
		slog.WarnContext(ctx, "arrow measuring: still running", "err", err)
	}
}

func (m *measuring) installedRow(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	row, err := m.rows.ResolveCatalogued(ctx, ns)
	if err != nil {
		return "", err
	}
	arrow, err := m.axArrow.Get(ctx, row.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return "", fmt.Errorf("%s was forgotten: %w", row, apperrors.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", row, err)
	}
	if arrow.InstalledAt.IsZero() {
		return "", fmt.Errorf("%s is not installed: %w", row, apperrors.ErrStateViolation)
	}
	return row, nil
}
