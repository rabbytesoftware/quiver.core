package readfault

import (
	"context"
	"errors"
	"fmt"
	"slices"

	asynxModels "github.com/char2cs/asynx/models"

	eventstore "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func Of(
	ns domain.Namespace,
	err error,
) error {
	if canPass(err) {
		return fmt.Errorf("read the state of %s: %w", ns, err)
	}
	unreadable := apperrors.NewAffectedArrows(apperrors.ErrStateUnreadable, []domain.Namespace{ns})
	return fmt.Errorf("%w: %w", unreadable, err)
}

func canPass(
	err error,
) bool {
	passing := []error{
		eventstore.ErrRead,
		context.Canceled,
		context.DeadlineExceeded,
		asynxModels.ErrContextCancelled,
		asynxModels.ErrShuttingDown,
	}
	return slices.ContainsFunc(passing, func(
		cause error,
	) bool {
		return errors.Is(err, cause)
	})
}
