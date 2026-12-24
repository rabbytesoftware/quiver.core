package rule

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func Refused(
	reason error,
) error {
	return fmt.Errorf("%w: %w", asynxModels.ErrValidation, reason)
}

func RequireWaiting(
	queue downloadjob.Queue,
	id string,
) error {
	job, found := queue.Find(id)
	if !found {
		return Refused(apperrors.ErrDownloadNotFound)
	}
	if job.Stage.Finished() {
		return Refused(apperrors.ErrDownloadFinished)
	}
	if !job.Stage.Waiting() {
		return Refused(apperrors.ErrDownloadAlreadyInstalling)
	}
	return nil
}

func RequireInstalling(
	queue downloadjob.Queue,
	id string,
) error {
	job, found := queue.Find(id)
	if !found {
		return Refused(apperrors.ErrDownloadNotFound)
	}
	if job.Stage != downloadjob.StageInstalling {
		return Refused(apperrors.ErrStateViolation)
	}
	return nil
}

func RequireFront(
	queue downloadjob.Queue,
	id string,
) error {
	if err := RequireWaiting(queue, id); err != nil {
		return err
	}
	front, _ := queue.Front()
	if front.ID != id {
		return Refused(apperrors.ErrDownloadNotFront)
	}
	return nil
}
