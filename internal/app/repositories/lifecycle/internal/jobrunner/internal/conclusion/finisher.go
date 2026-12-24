package conclusion

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Finisher interface {
	Finish(
		ctx context.Context,
		job downloadjob.Job,
	) error
}
