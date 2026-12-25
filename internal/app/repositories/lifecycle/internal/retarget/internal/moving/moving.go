package moving

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Moving interface {
	Renaming

	GoOn(
		ctx context.Context,
		job downloadjob.Job,
		read func(
			ctx context.Context,
		) (models.Release, error),
	) error
	Settle(
		ctx context.Context,
		owner domain.Namespace,
		kept []domain.Namespace,
	) error
}

type moving struct {
	arrow   Arrow
	runtime Runtime
	folders Folders
	ports   Ports
	links   Links
}

func New(
	arrow Arrow,
	runtime Runtime,
	folders Folders,
	ports Ports,
	links Links,
) Moving {
	return &moving{arrow: arrow, runtime: runtime, folders: folders, ports: ports, links: links}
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
	if err := m.giveUpName(ctx, job.Namespace, job.SwitchTo); err != nil {
		return err
	}
	return m.Settle(ctx, job.SwitchTo, nil)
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
	for _, move := range done {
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

func (m *moving) giveUpName(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := m.links.RenameLinked(ctx, from, to); err != nil {
		return fmt.Errorf("move the extensions of %s: %w", from, err)
	}
	if err := m.removeOld(ctx, from); err != nil {
		return fmt.Errorf("remove the old row %s: %w", from, err)
	}
	return nil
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
	return m.giveUpName(ctx, from, to)
}

func (m *moving) Settle(
	ctx context.Context,
	owner domain.Namespace,
	kept []domain.Namespace,
) error {
	if err := m.runtime.SettleDepSync(ctx, owner, domainRuntime.DepSyncInfo{KeptDeps: kept}); err != nil {
		return fmt.Errorf("settle what %s needed: %w", owner, err)
	}
	return nil
}
