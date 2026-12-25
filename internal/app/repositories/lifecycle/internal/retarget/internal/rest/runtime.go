package rest

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	LeaveApps(
		ctx context.Context,
		names ...domain.Namespace,
	) (letBack func())
	IsAtRest(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	RequireEnded(
		ctx context.Context,
		ns domain.Namespace,
	) error
	AwaitRest(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
