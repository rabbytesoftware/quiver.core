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
)

type withdrawer struct {
	queue   Queue
	holding holding.Holding
	needs   hold.Needs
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

func endedMeanwhile(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrDownloadNotFound) || errors.Is(err, apperrors.ErrDownloadFinished)
}
