package dropping

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dropping struct {
	rows     Rows
	marker   Marker
	states   States
	needs    Needs
	retiring Retiring
}

func New(
	rows Rows,
	marker Marker,
	states States,
	needs Needs,
	retiring Retiring,
) *Dropping {
	return &Dropping{rows: rows, marker: marker, states: states, needs: needs, retiring: retiring}
}

func (d *Dropping) Drop(
	ctx context.Context,
	declared []domain.Namespace,
) error {
	marked := make([]domain.Namespace, 0, len(declared))
	for _, dependency := range declared {
		ns, err := d.mark(ctx, dependency)
		if errors.Is(err, apperrors.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("drop %s: %w", dependency, err)
		}
		marked = append(marked, ns)
	}
	for _, ns := range marked {
		d.LetGo(ctx, ns, byNobodyElse)
	}
	return nil
}

func (d *Dropping) mark(
	ctx context.Context,
	declared domain.Namespace,
) (domain.Namespace, error) {
	ns, err := d.rows.ResolveCatalogued(ctx, declared)
	if err != nil {
		return "", err
	}
	return ns, d.marker.MarkDropped(ctx, ns)
}

func byNobodyElse(
	context.Context,
) (bool, error) {
	return false, nil
}

func (d *Dropping) LetGo(
	ctx context.Context,
	ns domain.Namespace,
	isNamed func(
		ctx context.Context,
	) (bool, error),
) {
	isDropped := func(ctx context.Context) (bool, error) { return d.isDropped(ctx, ns, isNamed) }
	if err := d.letGo(ctx, ns, isDropped); err != nil {
		slog.InfoContext(ctx, "let go of what an update dropped: looked at again at the next start", "ns", ns, "err", err)
	}
}

func (d *Dropping) letGo(
	ctx context.Context,
	ns domain.Namespace,
	isDropped func(
		ctx context.Context,
	) (bool, error),
) error {
	dropped, err := isDropped(ctx)
	if err != nil {
		return err
	}
	if !dropped {
		return d.marker.MarkNeeded(ctx, ns)
	}
	state, err := d.states.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("state of %s: %w", ns, err)
	}
	if !state.IsInstalled() {
		return nil
	}
	return d.retiring.Retire(ctx, ns, state, isDropped)
}

func (d *Dropping) isDropped(
	ctx context.Context,
	ns domain.Namespace,
	isNamed func(
		ctx context.Context,
	) (bool, error),
) (bool, error) {
	arrow, err := d.rows.Get(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", ns, err)
	}
	wanted, err := d.retiring.IsWanted(ctx, *arrow)
	if err != nil || wanted {
		return false, err
	}
	named, err := d.needs.HasDependents(ctx, ns, "")
	if err != nil {
		return false, fmt.Errorf("who needs %s: %w", ns, err)
	}
	if named {
		return false, nil
	}
	named, err = isNamed(ctx)
	return err == nil && !named, err
}
