package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	installation.Runtime

	BeginStop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Methods(
		arrow domain.Arrow,
	) []domain.MethodEntry
	BeginUninstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	Settle(
		ctx context.Context,
		ns domain.Namespace,
	) error
	TakeNeeds(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkOutdated(
		ctx context.Context,
		ns domain.Namespace,
		addedDeps []domain.Namespace,
		removedDeps []domain.Namespace,
	) error
}
