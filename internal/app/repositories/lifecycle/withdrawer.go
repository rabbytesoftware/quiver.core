package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type withdrawer struct {
	runtime Runtime
	queue   Queue
	holding holding.Holding
	needs   hold.Needs
	abandon func(
		ns domain.Namespace,
	)
	letGo func(
		jobID string,
	)
	running func(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domain.Namespace, error)
	inTurn func(
		ctx context.Context,
		jobID string,
		work func() error,
	) error
	restore func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (w *withdrawer) Withdraw(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if w.needs.Cover(ns) {
		return fmt.Errorf("withdraw: a switch needs %s: %w", ns, apperrors.ErrDownloadAlreadyInstalling)
	}
	job, found, err := w.queue.Find(ctx, ns)
	if err != nil {
		return fmt.Errorf("withdraw: %w", err)
	}
	if found {
		err = w.cancel(ctx, job)
	}
	if err != nil && !endedMeanwhile(err) {
		return fmt.Errorf("withdraw: %w", err)
	}
	if err := w.holding.Drop(ns); err != nil {
		slog.WarnContext(ctx, "withdraw: delete the files an arrow kept", "ns", ns, "err", err)
	}
	return nil
}

func (w *withdrawer) requireNotInstalling(
	ctx context.Context,
	ns domain.Namespace,
) error {
	job, found, err := w.queue.Find(ctx, ns)
	if err != nil {
		return fmt.Errorf("find the job of %s: %w", ns, err)
	}
	if found && job.Stage == downloadjob.StageInstalling {
		return fmt.Errorf("job of %s: %w", ns, w.refuse(ctx, job, apperrors.ErrDownloadAlreadyInstalling))
	}
	return nil
}

func (w *withdrawer) hasJob(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	_, found, err := w.queue.Find(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("find the job of %s: %w", ns, err)
	}
	return found, nil
}

func (w *withdrawer) CancelJob(
	ctx context.Context,
	id string,
) error {
	queue, err := w.queue.Queue(ctx)
	if err != nil {
		return fmt.Errorf("find the job: %w", err)
	}
	job, found := queue.Find(id)
	if !found {
		return apperrors.ErrDownloadNotFound
	}
	return w.cancel(ctx, job)
}

func (w *withdrawer) cancel(
	ctx context.Context,
	job downloadjob.Job,
) error {
	refused := w.queue.Cancel(ctx, job.ID)
	if !errors.Is(refused, apperrors.ErrDownloadAlreadyInstalling) {
		return refused
	}
	if _, err := w.runtime.GetRuntime(ctx, job.Namespace); !errors.Is(err, apperrors.ErrStateUnreadable) {
		return w.refuse(ctx, job, refused)
	}
	if err := w.inTurn(ctx, job.ID, func() error { return w.endLost(ctx, job) }); err != nil {
		return err
	}
	w.putBack(ctx, job)
	return nil
}

func (w *withdrawer) refuse(
	ctx context.Context,
	job downloadjob.Job,
	refused error,
) error {
	running, err := w.running(ctx, job)
	if err != nil {
		slog.WarnContext(ctx, "cancel: whose step runs isn't known", "job", job.ID, "err", err)
	}
	if len(running) == 0 {
		return refused
	}
	return apperrors.NewAffectedArrows(apperrors.ErrDownloadAlreadyInstalling, running)
}

func (w *withdrawer) endLost(
	ctx context.Context,
	job downloadjob.Job,
) error {
	running, err := w.running(ctx, job)
	if len(running) > 0 {
		return apperrors.NewAffectedArrows(apperrors.ErrDownloadAlreadyInstalling, running)
	}
	if err != nil {
		return err
	}
	if err := w.queue.Finish(ctx, job.ID, downloadjob.Ending{Outcome: downloadjob.StageCancelled}); err != nil {
		return err
	}
	w.abandon(job.Namespace)
	w.letGo(job.ID)
	return nil
}

func (w *withdrawer) putBack(
	ctx context.Context,
	job downloadjob.Job,
) {
	if job.Verb != downloadjob.VerbUpdate {
		return
	}
	if err := w.restore(ctx, job.Namespace); err != nil {
		slog.WarnContext(ctx, "cancel: what was installed is restored without its badge, or at the next start", "ns", job.Namespace, "err", err)
	}
}

func (w *withdrawer) ForgetInstalled(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := w.holding.ForgetInstalled(ns); err != nil {
		slog.WarnContext(ctx, "withdraw: delete the manifest of what was installed", "ns", ns, "err", err)
	}
}

func endedMeanwhile(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrDownloadNotFound) || errors.Is(err, apperrors.ErrDownloadFinished)
}
