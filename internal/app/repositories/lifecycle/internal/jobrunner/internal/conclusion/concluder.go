package conclusion

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Concluder interface {
	Record(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Restore(
		ctx context.Context,
		job downloadjob.Job,
	) error
}
