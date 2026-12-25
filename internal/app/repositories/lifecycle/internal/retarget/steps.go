package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Steps interface {
	LookForApps(
		ctx context.Context,
	)
	SettlePorts(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginUpdate(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
}
