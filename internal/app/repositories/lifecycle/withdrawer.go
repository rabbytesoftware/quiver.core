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
	queue   Queue
	holding holding.Holding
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
		err = w.queue.Cancel(ctx, job.ID)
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
		return fmt.Errorf("job of %s: %w", ns, apperrors.ErrDownloadAlreadyInstalling)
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

func endedMeanwhile(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrDownloadNotFound) || errors.Is(err, apperrors.ErrDownloadFinished)
}
