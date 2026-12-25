package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/rest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Jobs interface {
	rest.Waits

	Find(
		ctx context.Context,
		ns domain.Namespace,
	) (downloadjob.Job, bool, error)
	RecordFailure(
		ctx context.Context,
		jobID string,
		reason error,
	) error
}
