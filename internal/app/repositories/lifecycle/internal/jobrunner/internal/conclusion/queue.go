package conclusion

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Queue interface {
<<<<<<< HEAD
	Queue(
		ctx context.Context,
	) (downloadjob.Queue, error)
	RecordSteps(
		ctx context.Context,
		id string,
	) error
=======
>>>>>>> 0bde1c23
	Finish(
		ctx context.Context,
		id string,
		ending downloadjob.Ending,
	) error
}
