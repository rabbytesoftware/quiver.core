package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Runtime interface {
	Settle(
		ctx context.Context,
		ns domain.Namespace,
	) error
	RequireEnded(
		ctx context.Context,
		ns domain.Namespace,
	) error
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	LookForApps(
		ctx context.Context,
	)
	Prepare(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	GetRuntime(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	BeginExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	SettlePorts(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginUpdate(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	Forget(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
