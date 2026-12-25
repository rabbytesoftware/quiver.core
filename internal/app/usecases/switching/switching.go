package switching

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Switching interface {
	Switch(
		ctx context.Context,
		ns domain.Namespace,
		selector string,
		userVars map[string]string,
	) (job downloadjob.Job, queued bool, err error)
}
