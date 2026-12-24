package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Settler interface {
	Settling(
		ns domain.Namespace,
	) bool
	Outcome(
		ns domain.Namespace,
	) (<-chan error, func())
	RestoreAbandoned(
		ctx context.Context,
		ns domain.Namespace,
	)
	RestoreInterrupted(
		ctx context.Context,
		ns domain.Namespace,
	) error
	IsDecided(
		ns domain.Namespace,
	) bool
	KnowsWhatRuns(
		ns domain.Namespace,
	) bool
	Record(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
}
