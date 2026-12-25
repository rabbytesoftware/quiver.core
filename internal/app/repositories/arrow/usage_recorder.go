package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type UsageRecorder interface {
	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
