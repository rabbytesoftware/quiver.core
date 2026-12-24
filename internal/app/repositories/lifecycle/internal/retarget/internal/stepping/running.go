package stepping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type running struct {
	job  downloadjob.Job
	stop context.CancelCauseFunc
}
