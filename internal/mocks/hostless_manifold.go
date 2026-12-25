package mocks

import (
	"context"
	"errors"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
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

func (*HostlessManifold) FreshSnapshot(
	_ context.Context,
	_ domain.Namespace,
) (domain.RefSnapshot, error) {
	return domain.RefSnapshot{}, ErrNoHost
}

func (*HostlessManifold) RepoMetadata(
	_ context.Context,
	_ domain.Namespace,
) (domain.RepoMetadata, error) {
	return domain.RepoMetadata{}, ErrNoHost
}
