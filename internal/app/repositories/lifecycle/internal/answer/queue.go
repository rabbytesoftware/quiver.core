package answer

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Queue interface {
	Find(
		ctx context.Context,
		ns domain.Namespace,
	) (downloadjob.Job, bool, error)
}
