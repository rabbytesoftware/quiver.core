package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockAdvanceToAccepted struct {
	AdvanceToAcceptedFn func(
		ctx context.Context,
		ns domain.Namespace,
		accepts func(extension domain.Arrow) bool,
	) (bool, error)
}

func (m *MockAdvanceToAccepted) AdvanceToAccepted(
	ctx context.Context,
	ns domain.Namespace,
	accepts func(extension domain.Arrow) bool,
) (bool, error) {
	if m.AdvanceToAcceptedFn == nil {
		return false, nil
	}
	return m.AdvanceToAcceptedFn(ctx, ns, accepts)
}
