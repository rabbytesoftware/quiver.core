package extension_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type manifests struct {
	parents    []domain.Arrow
	parentsErr error
	held       map[domain.Namespace]*domain.Arrow
}

func (m manifests) ParentVersions(
	context.Context,
	domain.Namespace,
) ([]domain.Arrow, error) {
	return m.parents, m.parentsErr
}

func (m manifests) HeldManifest(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	arrow, held := m.held[ns]
	return arrow, held
}
