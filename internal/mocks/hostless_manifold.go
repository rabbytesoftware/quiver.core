package mocks

import (
	"context"
	"errors"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/patience"
)

var ErrNoHost = errors.New("mocks: no host in this test")

type HostlessManifold struct {
	manifold.Manifold
}

func (*HostlessManifold) Snapshot(
	_ context.Context,
	_ domain.Namespace,
) (domain.RefSnapshot, error) {
	return domain.RefSnapshot{}, ErrNoHost
}

func (m *HostlessManifold) Patient() manifold.Patient {
	return patience.New(m)
}

func (*HostlessManifold) FreshSnapshot(
	_ context.Context,
	_ domain.Namespace,
) (domain.RefSnapshot, error) {
	return domain.RefSnapshot{}, ErrNoHost
}

func (*HostlessManifold) Stars(
	_ context.Context,
	_ domain.Namespace,
	known *int,
	checkedAt time.Time,
) (stars *int, askedAt time.Time, err error) {
	return known, checkedAt, ErrNoHost
}
