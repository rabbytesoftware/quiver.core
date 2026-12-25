package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Drops interface {
	MakeWay(
		ctx context.Context,
		job downloadjob.Job,
		target domain.Arrow,
		added []domain.Namespace,
	) error
	Return(
		ctx context.Context,
		target domain.Arrow,
	) error
	GiveBack(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Arrow,
		added []domain.Namespace,
	) error
}
