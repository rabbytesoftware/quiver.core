package runtime

import (
	"context"
	"errors"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/cli/commands/runtime/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	waitStep     = "wait for the downloads before it"
	downloadStep = "download the files"
	listClosed   = "the download list closed"
)

type followedJob struct {
	id      string
	subject string
	queues  <-chan download.QueueEventDTO
}

func followJob(
	ctx context.Context,
	cli *client.Client,
	id string,
	subject string,
) (followedJob, error) {
	if id == "" {
		return followedJob{}, nil
	}
	queues, err := cli.SubscribeDownloads(ctx)
	if err != nil {
		return followedJob{}, err
	}
	return followedJob{id: id, subject: subject, queues: queues}, nil
}

func (f followedJob) untilItEnds(
	ctx context.Context,
	show progress.Show,
) (download.JobDTO, error) {
	current := ""
	job, err := f.next(ctx)
	for err == nil && job.FinishedAt == nil {
		current = changeStep(current, stepOf(job), show)
		job, err = f.next(ctx)
	}
	if err != nil {
		return download.JobDTO{}, err
	}
	closeStep(current, endOf(job), show)
	return job, f.refusalOf(job)
}

func (f followedJob) next(
	ctx context.Context,
) (download.JobDTO, error) {
	for {
		event, open := progress.Receive(ctx, f.queues)
		if !open {
			return download.JobDTO{}, f.lost(ctx)
		}
		if event.Event == download.QueueEvent {
			return f.find(event.Jobs)
		}
	}
}

func (f followedJob) lost(
	ctx context.Context,
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return jobError{subject: f.subject, message: listClosed}
}

func (f followedJob) following(
	show progress.Show,
) func(
	ctx context.Context,
	queues <-chan download.QueueEventDTO,
) (download.JobDTO, error) {
	return func(
		ctx context.Context,
		queues <-chan download.QueueEventDTO,
	) (download.JobDTO, error) {
		f.queues = queues
		return f.untilItEnds(ctx, show)
	}
}

func (f followedJob) hasLost(
	err error,
) bool {
	return errors.Is(err, jobError{subject: f.subject, message: listClosed})
}

func (f followedJob) find(
	jobs []download.JobDTO,
) (download.JobDTO, error) {
	at := slices.IndexFunc(jobs, func(job download.JobDTO) bool { return job.ID == f.id })
	if at < 0 {
		return download.JobDTO{}, jobError{subject: f.subject, message: "no longer in the download list"}
	}
	return jobs[at], nil
}

func (f followedJob) refusalOf(
	job download.JobDTO,
) error {
	if job.Stage == string(downloadjob.StageCancelled) {
		return jobError{subject: f.subject, message: job.Stage}
	}
	if job.Failure == nil || job.Failure.Code == apperrors.CodeStepFailed {
		return nil
	}
	return jobError{subject: f.subject, message: job.Failure.Message}
}

func stepOf(
	job download.JobDTO,
) string {
	if job.Stage == string(downloadjob.StageDownloading) {
		return downloadStep
	}
	if job.Position != nil && *job.Position > 0 {
		return waitStep
	}
	return ""
}

func endOf(
	job download.JobDTO,
) component.StepState {
	switch job.Stage {
	case string(downloadjob.StageFailed):
		return component.StepFailed
	case string(downloadjob.StageCancelled):
		return component.StepCancelled
	}
	return component.StepDone
}

func closeStep(
	current string,
	state component.StepState,
	show progress.Show,
) {
	if current == "" {
		return
	}
	show(current, state)
}

func changeStep(
	current string,
	next string,
	show progress.Show,
) string {
	if current == next {
		return current
	}
	closeStep(current, component.StepDone, show)
	if next != "" {
		show(next, component.StepRunning)
	}
	return next
}
