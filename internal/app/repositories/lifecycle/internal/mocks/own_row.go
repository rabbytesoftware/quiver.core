package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockOwnRow struct {
	Own       domain.Namespace
	FollowErr error
	Followed  []string
}

func (m *MockOwnRow) IsOwn(
	ns domain.Namespace,
) bool {
	return m.Own != "" && ns.BareNamespace() == m.Own
}

func (m *MockOwnRow) Follow(
	_ context.Context,
	channel string,
) error {
	m.Followed = append(m.Followed, channel)
	return m.FollowErr
}
