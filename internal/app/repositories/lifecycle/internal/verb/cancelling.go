package verb

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Cancelling interface {
	CancelJob(
		ctx context.Context,
		id string,
	) error
	Withdraw(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
