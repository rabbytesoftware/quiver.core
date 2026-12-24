package extensionrows_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type kept struct {
	parents []domain.Arrow
	err     error
	held    map[domain.Namespace]*domain.Arrow
}

func (k kept) ParentVersions(
	context.Context,
	domain.Namespace,
) ([]domain.Arrow, error) {
	return k.parents, k.err
}

func (k kept) HeldManifest(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	arrow, held := k.held[ns]
	return arrow, held
}
