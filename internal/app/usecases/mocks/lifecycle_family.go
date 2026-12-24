package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockLifecycleFamily struct{}

func (MockLifecycleFamily) ChangeParent(
	ctx context.Context,
	_ domain.Namespace,
	change func(
		ctx context.Context,
	) error,
) error {
	return change(ctx)
}
