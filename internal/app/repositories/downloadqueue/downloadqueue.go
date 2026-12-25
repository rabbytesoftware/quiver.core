package downloadqueue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	downloadqueueinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/lookout"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/meter"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/writerace"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	sendAttempts = 100
	lookEvery    = time.Second
)

type DownloadQueue interface {
	Recording
	Waiting

	Enqueue(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Advance(
		ctx context.Context,
		id string,
		stage downloadjob.Stage,
	) error
	Replan(
		ctx context.Context,
		id string,
		target domain.Available,
		retired []domain.Namespace,
	) error
	Finish(
		ctx context.Context,
		id string,
		ending downloadjob.Ending,
	) error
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
	Report(
		ctx context.Context,
		id string,
		progress downloadjob.Progress,
	)
	Find(
		ctx context.Context,
		ns domain.Namespace,
	) (downloadjob.Job, bool, error)
	Queue(
		ctx context.Context,
	) (downloadjob.Queue, error)
	OnChanged(
		react func(ctx context.Context, queue downloadjob.Queue),
	) error
	OnProgress(
		react func(ctx context.Context, id string, progress downloadjob.Progress),
	) error
	Shutdown(
		ctx context.Context,
	) error
}

type downloadQueue struct {
	downloadqueueinternal.Hooks

	ax      asynx.Asynx[downloadjob.Queue]
	meter   meter.Meter
	lookout lookout.Lookout
	history int

	reporting sync.Mutex
}

func New(
	ax asynx.Asynx[downloadjob.Queue],
	opts ...Option,
) (DownloadQueue, error) {
	chosen := optionsOf(opts)
	settings := config.GetDownloads()
	interval, err := time.ParseDuration(settings.ProgressInterval)
	if err != nil {
		return nil, fmt.Errorf("download queue: progress interval: %w", err)
	}
	queue := &downloadQueue{ax: ax, meter: meter.New(interval, chosen.now), history: settings.History}
	queue.Hooks = downloadqueueinternal.NewHooks(ax, queue.Queue)
	queue.lookout = lookout.New(lookEvery, chosen.alarm, queue.tellStalled)
	return queue, nil
}

func Stored(
	ctx context.Context,
	ax asynx.Asynx[downloadjob.Queue],
) (downloadjob.Queue, error) {
	queue, err := ax.Get(ctx, commands.LocalQueue)
	if errors.Is(err, asynxModels.ErrNotFound) {
		return downloadjob.Queue{}, nil
	}
	if err != nil {
		return downloadjob.Queue{}, fmt.Errorf("read the download queue: %w", err)
	}
	return queue, nil
}

func (d *downloadQueue) Enqueue(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return d.send(ctx, "enqueue", commands.Enqueue{Job: job})
}

func (d *downloadQueue) Advance(
	ctx context.Context,
	id string,
	stage downloadjob.Stage,
) error {
	progress, err := d.progressOf(ctx, id)
	if err != nil {
		return fmt.Errorf("advance: %w", err)
	}
	d.meter.Rest(id)
	return d.send(ctx, "advance", commands.AdvanceStage{ID: id, Stage: stage, Progress: progress})
}

func (d *downloadQueue) Replan(
	ctx context.Context,
	id string,
	target domain.Available,
	retired []domain.Namespace,
) error {
	return d.send(ctx, "replan", commands.Replan{ID: id, Target: target, Retired: retired})
}

func (d *downloadQueue) RecordSteps(
	ctx context.Context,
	id string,
) error {
	return d.send(ctx, "record steps", commands.RecordSteps{ID: id})
}

func (d *downloadQueue) RecordFailure(
	ctx context.Context,
	id string,
	reason error,
) error {
	code, sentence, detail := apperrors.Describe(reason)
	return d.send(ctx, "record failure", commands.RecordFailure{ID: id, Reason: downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: code, Message: sentence, Detail: detail,
	}})
}

func (d *downloadQueue) Finish(
	ctx context.Context,
	id string,
	ending downloadjob.Ending,
) error {
	progress, err := d.progressOf(ctx, id)
	if err != nil {
		return fmt.Errorf("finish: %w", err)
	}
	return d.end(ctx, "finish", id, commands.Finish{
		ID: id, Ending: ending, Progress: progress, At: time.Now().UTC(), History: d.history,
	})
}

func (d *downloadQueue) end(
	ctx context.Context,
	op string,
	id string,
	cmd asynxModels.Command[downloadjob.Queue],
) error {
	if err := d.send(ctx, op, cmd); err != nil {
		return err
	}
	d.reporting.Lock()
	defer d.reporting.Unlock()
	d.meter.Forget(id)
	return nil
}

func (d *downloadQueue) Pause(
	ctx context.Context,
	id string,
) error {
	return d.send(ctx, "pause", commands.Pause{ID: id})
}

func (d *downloadQueue) Resume(
	ctx context.Context,
	id string,
) error {
	d.meter.Rest(id)
	return d.send(ctx, "resume", commands.Resume{ID: id})
}

func (d *downloadQueue) Move(
	ctx context.Context,
	id string,
	position int,
) error {
	return d.send(ctx, "move", commands.Move{ID: id, Position: position})
}

func (d *downloadQueue) Cancel(
	ctx context.Context,
	id string,
) error {
	progress, err := d.progressOf(ctx, id)
	if err != nil {
		return fmt.Errorf("cancel: %w", err)
	}
	return d.end(ctx, "cancel", id, commands.Cancel{
		ID: id, Progress: progress, At: time.Now().UTC(), History: d.history,
	})
}

func (d *downloadQueue) ClearFinished(
	ctx context.Context,
) error {
	queue, err := Stored(ctx, d.ax)
	if err != nil {
		return fmt.Errorf("clear finished: %w", err)
	}
	if err := d.send(ctx, "clear finished", commands.ClearFinished{}); err != nil {
		return err
	}
	for _, job := range queue.Finished() {
		d.meter.Forget(job.ID)
	}
	return nil
}

func (d *downloadQueue) Report(
	ctx context.Context,
	id string,
	progress downloadjob.Progress,
) {
	taken, resized := d.record(ctx, id, progress)
	if !taken {
		return
	}
	if resized {
		d.Resized(ctx)
	}
	d.lookout.Begin()
	if reading, due := d.meter.Due(id); due {
		d.Progressed(ctx, id, reading)
	}
}

func (d *downloadQueue) record(
	ctx context.Context,
	id string,
	progress downloadjob.Progress,
) (taken, resized bool) {
	d.reporting.Lock()
	defer d.reporting.Unlock()
	if !d.meter.Knows(id) && !d.isUnfinished(ctx, id) {
		return false, false
	}
	return true, d.meter.Record(id, progress)
}

func (d *downloadQueue) isUnfinished(
	ctx context.Context,
	id string,
) bool {
	queue, err := Stored(ctx, d.ax)
	if err != nil {
		slog.WarnContext(ctx, "download queue: a report was dropped", "job", id, "err", err)
		return false
	}
	job, found := queue.Find(id)
	return found && !job.Stage.Finished()
}

func (d *downloadQueue) tellStalled() (goesOn bool) {
	for id, progress := range d.meter.Stalled() {
		d.Progressed(context.Background(), id, progress)
	}
	return d.meter.Moves()
}

func (d *downloadQueue) Find(
	ctx context.Context,
	ns domain.Namespace,
) (downloadjob.Job, bool, error) {
	queue, err := d.Queue(ctx)
	if err != nil {
		return downloadjob.Job{}, false, err
	}
	job, found := queue.Unfinished(ns)
	return job, found, nil
}

func (d *downloadQueue) Queue(
	ctx context.Context,
) (downloadjob.Queue, error) {
	queue, err := Stored(ctx, d.ax)
	if err != nil {
		return downloadjob.Queue{}, err
	}
	return d.meter.Overlay(queue), nil
}

func (d *downloadQueue) Shutdown(
	ctx context.Context,
) error {
	d.lookout.Stop()
	return d.ax.Shutdown(ctx)
}

func (d *downloadQueue) progressOf(
	ctx context.Context,
	id string,
) (downloadjob.Progress, error) {
	queue, err := Stored(ctx, d.ax)
	if err != nil {
		return downloadjob.Progress{}, err
	}
	job, found := queue.Find(id)
	if !found {
		return downloadjob.Progress{}, nil
	}
	return d.meter.Of(job), nil
}

func (d *downloadQueue) send(
	ctx context.Context,
	op string,
	cmd asynxModels.Command[downloadjob.Queue],
) error {
	_, err := d.ax.Send(ctx, cmd)
	for attempt := 1; attempt < sendAttempts && writerace.Lost(err) && ctx.Err() == nil; attempt++ {
		_, err = d.ax.Send(ctx, cmd)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}
