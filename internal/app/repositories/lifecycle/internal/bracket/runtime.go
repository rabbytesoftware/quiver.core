package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	BeginExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	CheckUpdate(
		ctx context.Context,
		arrow *domain.Arrow,
		vars map[string]string,
	) error
	SettlePorts(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginUpdate(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
		targetRef string,
	) error
	Forget(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
