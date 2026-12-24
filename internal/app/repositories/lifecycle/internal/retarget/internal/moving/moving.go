package moving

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
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Moving interface {
	GoOn(
		ctx context.Context,
		job downloadjob.Job,
		read func(
			ctx context.Context,
		) (models.Release, error),
	) error
	Rename(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
		release models.Release,
	) error
	TakeAway(
		ctx context.Context,
		owner domain.Namespace,
		names []domain.Namespace,
		kept []domain.Namespace,
	) error
	FinishRenames(
		ctx context.Context,
		hold func(
			ctx context.Context,
			names ...domain.Namespace,
		) (letGo func(), err error),
	)
}

type moving struct {
	arrow   Arrow
	runtime Runtime
	folders Folders
	ports   Ports
	deps    Deps
}

func New(
	arrow Arrow,
	runtime Runtime,
	folders Folders,
	ports Ports,
	deps Deps,
) Moving {
	return &moving{arrow: arrow, runtime: runtime, folders: folders, ports: ports, deps: deps}
}

func (m *moving) GoOn(
	ctx context.Context,
	job downloadjob.Job,
	read func(
		ctx context.Context,
	) (models.Release, error),
) error {
	isWritten, err := m.isWritten(ctx, job.Namespace, job.SwitchTo)
	if err != nil {
		return err
	}
	if isWritten {
		return m.leaveOld(ctx, job)
	}
	release, err := read(ctx)
	if err != nil {
		return m.stay(ctx, job, fmt.Errorf("read the version %s goes to: %w", job.Namespace, err))
	}
	if err := m.moveAll(ctx, job.Namespace, job.SwitchTo, release); err != nil {
		return fmt.Errorf("move %s to %s: %w", job.Namespace, job.SwitchTo, err)
	}
	return m.leaveOld(ctx, job)
}

func (m *moving) isWritten(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) (bool, error) {
	previous, err := m.switchedFrom(ctx, to)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	return previous == from, err
}

func (m *moving) leaveOld(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if err := m.removeOld(ctx, job.Namespace); err != nil {
		return fmt.Errorf("remove the old row %s: %w", job.Namespace, err)
	}
	return m.TakeAway(ctx, job.SwitchTo, job.Retired, nil)
}

func (m *moving) stay(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) error {
	if !isLasting(reason) {
		return reason
	}
	moved, err := m.folders.MovedFolders()
	if err != nil {
		return &undoneError{reason: reason, cause: err}
	}
	if moved[job.SwitchTo] != job.Namespace {
		return &AbandonedError{cause: reason}
	}
	return giveUp(ctx, m.moves(), job.Namespace, job.SwitchTo, reason)
}

func (m *moving) moves() []move {
	return []move{m.folder, m.reservedPorts, m.runtime.RenameOutput, m.runtime.Inherit}
}

func (m *moving) moveAll(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	release models.Release,
) error {
	moves := m.moves()
	for done, move := range moves {
		if err := move(ctx, from, to); err != nil {
			return giveUp(ctx, moves[:done], from, to, err)
		}
	}
	if err := m.arrow.Retarget(ctx, from, to, release); err != nil {
		return giveUp(ctx, moves, from, to, err)
	}
	return nil
}

func giveUp(
	ctx context.Context,
	done []move,
	from domain.Namespace,
	to domain.Namespace,
	reason error,
) error {
	if !isLasting(reason) && !errors.Is(reason, apperrors.ErrStateViolation) {
		return reason
	}
	for _, move := range slices.Backward(done) {
		if err := move(ctx, to, from); err != nil {
			return &undoneError{reason: reason, cause: err}
		}
	}
	if !isLasting(reason) {
		return reason
	}
	return &AbandonedError{cause: reason}
}

func (m *moving) folder(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	return m.folders.Rehome(ctx, from, to, m.arrow.ListRows)
}

func (m *moving) reservedPorts(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	return m.ports.Reassign(ctx, from.String(), to.String())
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

func (m *moving) Rename(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	release models.Release,
) error {
	ctx = context.WithoutCancel(ctx)
	if err := m.folder(ctx, from, to); err != nil {
		return fmt.Errorf("move the folder of %s: %w", from, err)
	}
	if err := m.arrow.Retarget(ctx, from, to, release); err != nil {
		return errors.Join(err, m.folder(ctx, to, from))
	}
	return m.removeOld(ctx, from)
}

func (m *moving) TakeAway(
	ctx context.Context,
	owner domain.Namespace,
	names []domain.Namespace,
	kept []domain.Namespace,
) error {
	pending := domainRuntime.DepSyncInfo{LeftDeps: m.retire(ctx, owner, names, kept), KeptDeps: kept}
	if err := m.runtime.SettleDepSync(ctx, owner, pending); err != nil {
		return fmt.Errorf("remember what %s left: %w", owner, err)
	}
	return nil
}

func (m *moving) retire(
	ctx context.Context,
	owner domain.Namespace,
	names []domain.Namespace,
	kept []domain.Namespace,
) (left []domain.Namespace) {
	if len(names) == 0 {
		return nil
	}
	left, err := m.deps.Retire(ctx, owner, names, kept)
	if err != nil {
		slog.WarnContext(ctx, "switch: dependencies stay until the next start", "ns", owner, "left", left, "err", err)
	}
	return left
}
