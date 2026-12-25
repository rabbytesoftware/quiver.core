package mover

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const behindTheFront = 1

type Mover interface {
	MoveJob(
		ctx context.Context,
		id string,
		position int,
	) error
}

type jobMover struct {
	queue  Queue
	isFree IsFreeFn
}

func New(
	queue Queue,
	isFree IsFreeFn,
) Mover {
	return &jobMover{queue: queue, isFree: isFree}
}

func (m *jobMover) MoveJob(
	ctx context.Context,
	id string,
	position int,
) error {
	queue, err := m.queue.Queue(ctx)
	if err != nil {
		return fmt.Errorf("move: %w", err)
	}
	job, _ := queue.Find(id)
	front, _ := queue.Front()
	isTaken := queue.Paused || front.Stage == downloadjob.StageDownloading
	if position > 0 || !isTaken || !job.Stage.Waiting() {
		return m.queue.Move(ctx, id, position)
	}
	isFree, err := m.isFree(ctx, job)
	if err != nil {
		return fmt.Errorf("move: %w", err)
	}
	if isFree {
		return m.queue.Move(ctx, id, position)
	}
	if front.ID == id {
		return nil
	}
	return m.queue.Move(ctx, id, behindTheFront)
}
