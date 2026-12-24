package conclusion

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Queue interface {
	Finish(
		ctx context.Context,
		id string,
		ending downloadjob.Ending,
	) error
}
