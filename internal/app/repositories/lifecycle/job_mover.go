package lifecycle

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const behindTheFront = 1

type JobMover interface {
	MoveJob(
		ctx context.Context,
		id string,
		position int,
	) error
}

type mover struct {
	queue  MovableQueue
	isFree IsFreeFn
}

func NewJobMover(
	queue MovableQueue,
	isFree IsFreeFn,
) JobMover {
	return &mover{queue: queue, isFree: isFree}
}

func (m *mover) MoveJob(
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
	if isFree && !queue.IsBehindAnother(job) {
		return m.queue.Move(ctx, id, position)
	}
	if front.ID == id {
		return nil
	}
	return m.queue.Move(ctx, id, behindTheFront)
}
