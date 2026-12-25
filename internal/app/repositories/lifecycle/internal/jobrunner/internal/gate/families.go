package gate

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Families interface {
	Enter(
		ctx context.Context,
		job downloadjob.Job,
	) (done func(), entered bool, err error)
	IsFree(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
	OnFree(
		react func(),
	)
}
