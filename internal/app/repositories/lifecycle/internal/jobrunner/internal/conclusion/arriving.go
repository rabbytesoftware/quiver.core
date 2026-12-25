package conclusion

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Arriving interface {
	HasArrived(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
}
