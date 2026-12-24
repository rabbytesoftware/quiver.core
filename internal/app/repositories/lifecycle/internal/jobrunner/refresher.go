package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Refresher interface {
	Refresh(
		ctx context.Context,
		job downloadjob.Job,
	) error
}
