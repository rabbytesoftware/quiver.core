package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Extensions interface {
	Versions(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
	ParentVersions(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
	HeldManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, bool)
	NewestAccepted(
		ctx context.Context,
		ns domain.Namespace,
		accepts func(extension domain.Arrow) bool,
	) (*domain.Arrow, error)
}

func (s *arrowService) Versions(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	return s.store.Versions(ctx, ns)
}

func (s *arrowService) ParentVersions(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Arrow, error) {
	return s.store.ParentVersions(ctx, parent)
}

func (s *arrowService) HeldManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	return s.store.HeldManifest(ctx, ns)
}
