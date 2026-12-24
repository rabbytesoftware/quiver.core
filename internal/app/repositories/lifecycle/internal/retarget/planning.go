package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Planning interface {
	Plan(
		ctx context.Context,
		job downloadjob.Job,
	) (planned downloadjob.Job, isInstalled bool, err error)
	Rename(
		ctx context.Context,
		job downloadjob.Job,
	) error
	FinishRenames(
		ctx context.Context,
		jobs []downloadjob.Job,
	)
}
