package commands

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

func measured(
	job downloadjob.Job,
	progress downloadjob.Progress,
) downloadjob.Job {
	job.Files = progress.Files
	job.Received = progress.Received
	job.Total = progress.Total
	return job
}
