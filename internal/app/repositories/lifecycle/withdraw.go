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
	return withdrawFrom(l.queue)(ctx, ns)
}

func withdrawFrom(
	queue Queue,
) func(ctx context.Context, ns domain.Namespace) error {
	return func(ctx context.Context, ns domain.Namespace) error {
		job, waiting, err := queue.Find(ctx, ns)
		if err != nil {
			return fmt.Errorf("withdraw: %w", err)
		}
		if !waiting {
			return nil
		}
		err = queue.Cancel(ctx, job.ID)
		if err == nil || nothingToWithdraw(err) {
			return nil
		}
		return fmt.Errorf("withdraw: %w", err)
	}
}

func nothingToWithdraw(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrDownloadNotFound) ||
		errors.Is(err, apperrors.ErrDownloadFinished) ||
		errors.Is(err, apperrors.ErrDownloadAlreadyInstalling)
}
