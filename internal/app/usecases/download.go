package usecases

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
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

type downloadUsecase struct {
	queue     downloadqueue.DownloadQueue
	lifecycle lifecycle.Lifecycle
	mover     lifecycle.JobMover
}

func NewDownloadUsecase(
	queue downloadqueue.DownloadQueue,
<<<<<<< HEAD
	lc lifecycle.Lifecycle,
) DownloadUsecase {
	return &downloadUsecase{queue: queue, lifecycle: lc}
=======
	lifecycle lifecycle.Lifecycle,
	mover lifecycle.JobMover,
) DownloadUsecase {
	return &downloadUsecase{queue: queue, lifecycle: lifecycle, mover: mover}
>>>>>>> 0bde1c23
}

func (u *downloadUsecase) Queue(
	ctx context.Context,
) (downloadjob.Queue, error) {
	queue, err := u.queue.Queue(ctx)
	if err != nil {
		return downloadjob.Queue{}, fmt.Errorf("read downloads: %w", err)
	}
	return queue, nil
}

func (u *downloadUsecase) Pause(
	ctx context.Context,
	id string,
) error {
	if err := u.queue.Pause(ctx, id); err != nil {
		return fmt.Errorf("pause download: %w", err)
	}
	return nil
}

func (u *downloadUsecase) Resume(
	ctx context.Context,
	id string,
) error {
	if err := u.queue.Resume(ctx, id); err != nil {
		return fmt.Errorf("resume download: %w", err)
	}
	return nil
}

func (u *downloadUsecase) Move(
	ctx context.Context,
	id string,
	position int,
) error {
	if err := u.mover.MoveJob(ctx, id, position); err != nil {
		return fmt.Errorf("move download: %w", err)
	}
	return nil
}

func (u *downloadUsecase) Cancel(
	ctx context.Context,
	id string,
) error {
	if err := u.lifecycle.CancelJob(ctx, id); err != nil {
		return fmt.Errorf("cancel download: %w", err)
	}
	return nil
}

func (u *downloadUsecase) ClearFinished(
	ctx context.Context,
) error {
	if err := u.queue.ClearFinished(ctx); err != nil {
		return fmt.Errorf("clear finished downloads: %w", err)
	}
	return nil
}
