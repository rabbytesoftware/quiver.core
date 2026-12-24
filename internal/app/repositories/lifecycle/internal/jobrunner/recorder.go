package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Recorder interface {
	Record(
		ctx context.Context,
		job downloadjob.Job,
	) error
}
