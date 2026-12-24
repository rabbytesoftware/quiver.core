package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Handover interface {
	EndRuns(
		ctx context.Context,
		jobID string,
	) error
	Inherit(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
}
