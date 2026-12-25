package moving

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *moving) FinishRenames(
	ctx context.Context,
	hold func(
		ctx context.Context,
		names ...domain.Namespace,
	) (letGo func(), err error),
) {
	halves, err := m.halves(ctx)
	if err != nil {
		slog.WarnContext(ctx, "switch: which renames were cut off can't be told", "err", err)
	}
	for _, half := range halves {
		m.finish(ctx, half, hold)
	}
}

func (m *moving) halves(
	ctx context.Context,
) ([]halfRename, error) {
	rows, err := m.arrow.ListRows(ctx)
	if err != nil {
		return nil, fmt.Errorf("list rows: %w", err)
	}
	moved, err := m.folders.MovedFolders()
	if err != nil {
		return nil, err
	}
	halves, err := m.written(ctx, rows)
	return append(halves, unwritten(rows, moved)...), err
}

func unwritten(
	rows []domain.Namespace,
	moved map[domain.Namespace]domain.Namespace,
) (halves []halfRename) {
	for to, from := range moved {
		if slices.Contains(rows, to) || !slices.Contains(rows, from) {
			continue
		}
		halves = append(halves, halfRename{from: from, to: to})
	}
	return halves
}

func (m *moving) written(
	ctx context.Context,
	rows []domain.Namespace,
) (halves []halfRename, err error) {
	for _, to := range rows {
		from, readErr := m.switchedFrom(ctx, to)
		err = errors.Join(err, readErr)
		if !slices.Contains(rows, from) {
			continue
		}
		halves = append(halves, halfRename{from: from, to: to, isWritten: true})
	}
	return halves, err
}

func (m *moving) switchedFrom(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	row, err := m.arrow.Get(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", ns, err)
	}
	return row.SwitchedFrom, nil
}

func (m *moving) finish(
	ctx context.Context,
	half halfRename,
	hold func(
		ctx context.Context,
		names ...domain.Namespace,
	) (letGo func(), err error),
) {
	if err := m.finishHeld(ctx, half, hold); err != nil {
		slog.WarnContext(ctx, "switch: a rename that was cut off stays as it is", "from", half.from, "to", half.to, "err", err)
	}
}

func (m *moving) finishHeld(
	ctx context.Context,
	half halfRename,
	hold func(
		ctx context.Context,
		names ...domain.Namespace,
	) (letGo func(), err error),
) error {
	letGo, err := hold(ctx, half.from, half.to)
	if err != nil {
		return err
	}
	defer letGo()
	halves, err := m.halves(ctx)
	if !slices.Contains(halves, half) {
		return err
	}
	if !half.isWritten {
		return m.folder(ctx, half.to, half.from)
	}
	state, err := m.runtime.GetState(ctx, half.from)
	if err != nil {
		return fmt.Errorf("get state of %s: %w", half.from, err)
	}
	if isInstalled(state) {
		return m.arrow.ReleaseName(ctx, half.from)
	}
	if err := m.folder(ctx, half.from, half.to); err != nil {
		return err
	}
	return m.giveUpName(ctx, half.from, half.to)
}

func isInstalled(
	state domain.ArrowState,
) bool {
	return state != "" && state != domain.ArrowStateAbsent && state != domain.ArrowStateRemoved
}
