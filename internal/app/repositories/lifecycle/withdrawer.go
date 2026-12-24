package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type withdrawer struct {
	runtime Runtime
	queue   Queue
	holding holding.Holding
	abandon func(
		ns domain.Namespace,
	)
}

func (w *withdrawer) Withdraw(
	ctx context.Context,
	ns domain.Namespace,
) error {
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
	_, err := w.runtime.GetRuntime(ctx, job.Namespace)
	if !errors.Is(err, apperrors.ErrStateUnreadable) {
		return refused
	}
	if err := w.queue.Finish(ctx, job.ID, downloadjob.Ending{Outcome: downloadjob.StageCancelled}); err != nil {
		return err
	}
	w.abandon(job.Namespace)
	return nil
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
