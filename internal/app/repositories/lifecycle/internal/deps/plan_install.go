package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (d *deps) MarkWanted(
	ctx context.Context,
	ns domain.Namespace,
) error {
	exists, err := d.arrow.Exists(ctx, ns)
	if err != nil {
		return fmt.Errorf("install: %w", err)
	}
	if !exists {
		return fmt.Errorf("install: %w", apperrors.ErrNotFound)
	}
	if err := d.arrow.MarkUserInstalled(ctx, ns); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	return nil
}

func (d *deps) PlanInstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (target domain.Available, needed bool, err error) {
	needed, err = d.advancedNeedsInstall(ctx, ns)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	if !needed {
		return d.planMissing(ctx, ns)
	}
	if _, err := d.graph.Resolve(ctx, ns); err != nil {
		return domain.Available{}, false, fmt.Errorf("install: resolve deps: %w", err)
	}
	if err := d.runtime.Prepare(ctx, orderFor(downloadjob.Job{}, ns, vars)); err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	target, err = d.recordedTarget(ctx, ns)
	return target, err == nil, err
}

func (d *deps) advancedNeedsInstall(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	needed, err := d.stateNeedsInstall(ctx, ns)
	if err != nil || !needed {
		return false, err
	}
	if err := d.advanceToAvailable(ctx, ns); err != nil {
		return false, err
	}
	return d.stateNeedsInstall(ctx, ns)
}

func (d *deps) planMissing(
	ctx context.Context,
	ns domain.Namespace,
) (target domain.Available, needed bool, err error) {
	plan, err := d.graph.Resolve(ctx, ns)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("install: resolve deps: %w", err)
	}
	missing, err := d.OrdersOf(ctx, downloadjob.Job{}, namespacesOf(plan))
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	if len(missing) == 0 {
		return domain.Available{}, false, nil
	}
	target, err = d.recordedTarget(ctx, ns)
	return target, err == nil, err
}

func namespacesOf(
	plan models.Plan,
) []domain.Namespace {
	namespaces := make([]domain.Namespace, 0, len(plan))
	for _, entry := range plan {
		namespaces = append(namespaces, entry.Namespace)
	}
	return namespaces
}

func (d *deps) recordedTarget(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Available, error) {
	row, err := d.arrow.Get(ctx, ns)
	if err != nil {
		return domain.Available{}, fmt.Errorf("install: get row: %w", err)
	}
	return domain.Available{Ref: row.Resolved.RefOr(ns.Ref()), Commit: row.Resolved.Commit}, nil
}

func (d *deps) advanceToAvailable(
	ctx context.Context,
	ns domain.Namespace,
) error {
	closeBracket, err := d.brackets.Open(ctx, ns)
	if err != nil {
		return err
	}
	defer closeBracket()
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if !slices.Contains([]domain.ArrowState{"", domain.ArrowStateAbsent, domain.ArrowStateRemoved}, state) {
		return nil
	}
	row, err := d.arrow.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("get row: %w", err)
	}
	if row.Available == nil {
		return nil
	}
	target, err := d.arrow.CheckAvailable(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "install: re-check the release ahead, acting on the recorded one",
			"ns", ns, "ahead", row.Available.Ref, "err", err)
		target = row.Available
	}
	if target == nil {
		return nil
	}

	err = d.arrow.Advance(ctx, ns, *target)
	if err == nil {
		return nil
	}
	if !errors.Is(err, apperrors.ErrNotFound) && !errors.Is(err, apperrors.ErrFetchFailed) {
		return fmt.Errorf("advance to %s: %w", target.Ref, err)
	}
	slog.WarnContext(ctx, "install: the release ahead cannot be read, installing the recorded one",
		"ns", ns, "ahead", target.Ref, "err", err)
	return nil
}
