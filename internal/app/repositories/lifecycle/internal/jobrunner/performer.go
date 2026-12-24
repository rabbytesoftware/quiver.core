package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Performer interface {
	PrepareOrders(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domainRuntime.RunOrder, error)
	Judge(
		ctx context.Context,
		job downloadjob.Job,
	) (target domain.Available, moved bool, err error)
	CarryOut(
		ctx context.Context,
		job downloadjob.Job,
	) error
}
