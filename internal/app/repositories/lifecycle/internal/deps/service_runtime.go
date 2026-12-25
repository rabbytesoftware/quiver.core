package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ServiceRuntime interface {
	CheckExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	BeginExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	AwaitStopped(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginService(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ServiceRuns(
		ctx context.Context,
	) ([]domain.Namespace, error)
}
