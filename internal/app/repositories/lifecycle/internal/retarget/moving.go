package retarget

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type moving struct {
	arrow   Arrow
	runtime Runtime
	folders Folders
	ports   Ports
	deps    TargetDeps
	targets *targets
}

func (m *moving) goOn(
	ctx context.Context,
	job downloadjob.Job,
) error {
	target, err := m.targets.of(ctx, job)
	if err != nil {
		return fmt.Errorf("read the version %s goes to: %w", job.Namespace, err)
	}
	m.runtime.LookForApps(ctx)
	moves := []func(
		ctx context.Context,
		job downloadjob.Job,
	) error{m.folder, m.reservedPorts, m.output, m.state, m.rowAt(releaseOf(target)), m.dependencies}
	for _, move := range moves {
		if err := move(ctx, job); err != nil {
			return fmt.Errorf("move %s to %s: %w", job.Namespace, job.SwitchTo, err)
		}
	}
	return nil
}

func (m *moving) folder(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return m.folders.Rehome(ctx, job.Namespace, job.SwitchTo, m.arrow.ListRows)
}

func (m *moving) reservedPorts(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return m.ports.Reassign(ctx, job.Namespace.String(), job.SwitchTo.String())
}

func (m *moving) output(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return m.runtime.RenameOutput(ctx, job.Namespace, job.SwitchTo)
}

func (m *moving) state(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return m.runtime.Inherit(ctx, job.Namespace, job.SwitchTo)
}

func (m *moving) rowAt(
	release models.Release,
) func(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return func(
		ctx context.Context,
		job downloadjob.Job,
	) error {
		if err := m.arrow.Retarget(ctx, job.Namespace, job.SwitchTo, release); err != nil {
			return err
		}
		return m.removeOld(ctx, job.Namespace)
	}
}

func (m *moving) removeOld(
	ctx context.Context,
	ns domain.Namespace,
) error {
	err := m.arrow.Remove(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	return err
}

func (m *moving) rename(
	ctx context.Context,
	job downloadjob.Job,
	release models.Release,
) error {
	ctx = context.WithoutCancel(ctx)
	if err := m.folder(ctx, job); err != nil {
		return err
	}
	err := m.arrow.Retarget(ctx, job.Namespace, job.SwitchTo, release)
	if err != nil {
		return errors.Join(err, m.folders.Rehome(ctx, job.SwitchTo, job.Namespace, m.arrow.ListRows))
	}
	return m.removeOld(ctx, job.Namespace)
}

func (m *moving) dependencies(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return m.takeAway(ctx, job.SwitchTo, job.Retired, domainRuntime.DepSyncInfo{})
}

func (m *moving) takeAway(
	ctx context.Context,
	owner domain.Namespace,
	names []domain.Namespace,
	pending domainRuntime.DepSyncInfo,
) error {
	left, err := m.deps.Retire(ctx, owner, names, pending.KeptDeps)
	if err != nil {
		slog.WarnContext(ctx, "switch: dependencies stay until the next start", "ns", owner, "left", left, "err", err)
	}
	if len(left) == 0 {
		return nil
	}
	pending.LeftDeps = append(pending.LeftDeps, left...)
	return m.runtime.SettleDepSync(ctx, owner, pending)
}

func releaseOf(
	target manifest.Fetched,
) models.Release {
	return models.Release{
		SelectorKind: target.Arrow.SelectorKind,
		Target:       target.Release,
		Manifest:     target.Raw,
		Filename:     target.Filename,
	}
}
