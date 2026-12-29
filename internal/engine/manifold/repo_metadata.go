package manifold

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *manifold) RepoMetadata(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RepoMetadata, error) {
	host, ok := m.hosts(ns)
	if !ok {
		return domain.RepoMetadata{}, fmt.Errorf("manifold: repo metadata %s: %w", ns, ErrNoHost)
	}
	return host.RepoMetadata(ctx, ns)
}
