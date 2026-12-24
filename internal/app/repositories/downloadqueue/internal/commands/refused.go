package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func refused(
	reason error,
) error {
	return fmt.Errorf("%w: %w", asynxModels.ErrValidation, reason)
}

func requireWaiting(
	current *downloadjob.Queue,
	id string,
) error {
	job, found := queueOf(current).Find(id)
	if !found {
		return refused(apperrors.ErrDownloadNotFound)
	}
	if job.Stage.Finished() {
		return refused(apperrors.ErrDownloadFinished)
	}
	if !job.Stage.Waiting() {
		return refused(apperrors.ErrDownloadAlreadyInstalling)
	}
	return nil
}

func requireInstalling(
	current *downloadjob.Queue,
	id string,
) error {
	job, found := queueOf(current).Find(id)
	if !found {
		return refused(apperrors.ErrDownloadNotFound)
	}
	if job.Stage != downloadjob.StageInstalling {
		return refused(apperrors.ErrStateViolation)
	}
	return nil
}

func requireFront(
	current *downloadjob.Queue,
	id string,
) error {
	if err := requireWaiting(current, id); err != nil {
		return err
	}
	front, _ := queueOf(current).Front()
	if front.ID != id {
		return refused(apperrors.ErrDownloadNotFront)
	}
	return nil
}
