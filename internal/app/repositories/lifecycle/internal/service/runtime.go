package service

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Runtime interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	GetRuntime(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	ReserveExecution(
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
	BeginStop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ServiceRuns(
		ctx context.Context,
	) ([]domain.Namespace, error)
}
