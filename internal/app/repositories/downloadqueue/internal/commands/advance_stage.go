package commands

import (
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type AdvanceStage struct {
	ID       string
	Stage    downloadjob.Stage
	Progress downloadjob.Progress
}

func (c AdvanceStage) AggregateID() string {
	return LocalQueue
}

func (c AdvanceStage) EventName() string {
	return "download.advanced." + LocalQueue
}

func (c AdvanceStage) ShouldSnapshot() bool {
	return true
}

func (c AdvanceStage) Validate(
	current *downloadjob.Queue,
) error {
	queue := queueOf(current)
	job, found := queue.Find(c.ID)
	if !found {
		return rule.Refused(apperrors.ErrDownloadNotFound)
	}
	if !job.Stage.CanAdvanceTo(c.Stage) {
		return rule.Refused(apperrors.ErrStateViolation)
	}
	if c.Stage == downloadjob.StageDownloading && !c.isFreeToDownload(queue) {
		return rule.Refused(apperrors.ErrStateViolation)
	}
	pausedDownload := queue.Paused && job.Stage == downloadjob.StageDownloading
	if c.Stage == downloadjob.StageInstalling && pausedDownload {
		return rule.Refused(apperrors.ErrStateViolation)
	}
	return nil
}

func (c AdvanceStage) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job, _ := queue.Find(c.ID)
	job.Stage = c.Stage
	job = job.Measured(c.Progress)
	if c.Stage == downloadjob.StageDownloading {
		return placed(queue, job, 0)
	}
	return withJob(queue, job)
}

func (c AdvanceStage) isFreeToDownload(
	queue downloadjob.Queue,
) bool {
	return !queue.Paused && !slices.ContainsFunc(queue.Jobs, func(job downloadjob.Job) bool {
		return job.ID != c.ID && job.Stage == downloadjob.StageDownloading
	})
}
