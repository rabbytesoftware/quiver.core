package usecases

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type DownloadUsecase interface {
	Queue(
		ctx context.Context,
	) (downloadjob.Queue, error)
	Pause(
		ctx context.Context,
		id string,
	) error
	Resume(
		ctx context.Context,
		id string,
	) error
	Move(
		ctx context.Context,
		id string,
		position int,
	) error
	Cancel(
		ctx context.Context,
		id string,
	) error
	ClearFinished(
		ctx context.Context,
	) error
}

func NewDownloadUsecase(
	queue downloadqueue.DownloadQueue,
) DownloadUsecase {
	return queue
}
