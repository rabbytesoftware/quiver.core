package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Concluder interface {
	IsDecided(
		job downloadjob.Job,
	) bool
	KnowsWhatRuns(
		job downloadjob.Job,
	) bool
	Record(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Restore(
		ctx context.Context,
		job downloadjob.Job,
	) error
}
