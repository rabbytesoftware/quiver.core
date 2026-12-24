package lifecycle

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (l *lifecycle) Withdraw(
	ctx context.Context,
	ns domain.Namespace,
) error {
	job, found, err := l.unfinished(ctx, ns)
	if err != nil {
		return fmt.Errorf("withdraw: %w", err)
	}
	if !found {
		return nil
	}
	err = l.queue.Cancel(ctx, job.ID)
	if err == nil || endedMeanwhile(err) {
		return nil
	}
	return fmt.Errorf("withdraw: %w", err)
}

func endedMeanwhile(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrDownloadNotFound) || errors.Is(err, apperrors.ErrDownloadFinished)
}
