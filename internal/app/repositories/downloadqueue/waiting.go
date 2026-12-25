package downloadqueue

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Waiting interface {
	AwaitClosing(
		ctx context.Context,
		id string,
		app domain.Namespace,
	) error
	EndWait(
		ctx context.Context,
		id string,
	) error
}

func (d *downloadQueue) AwaitClosing(
	ctx context.Context,
	id string,
	app domain.Namespace,
) error {
	awaited, err := d.awaitedBy(ctx, id)
	if err != nil {
		return fmt.Errorf("await closing: %w", err)
	}
	if awaited == app {
		return nil
	}
	return d.send(ctx, "await closing", commands.AwaitClosing{ID: id, App: app})
}

func (d *downloadQueue) EndWait(
	ctx context.Context,
	id string,
) error {
	awaited, err := d.awaitedBy(ctx, id)
	if err != nil {
		return fmt.Errorf("end wait: %w", err)
	}
	if awaited == "" {
		return nil
	}
	return d.send(ctx, "end wait", commands.EndWait{ID: id})
}

func (d *downloadQueue) awaitedBy(
	ctx context.Context,
	id string,
) (domain.Namespace, error) {
	queue, err := Stored(ctx, d.ax)
	if err != nil {
		return "", err
	}
	job, _ := queue.Find(id)
	return job.WaitingFor, nil
}
