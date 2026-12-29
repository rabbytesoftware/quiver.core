package manifold

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type found struct {
	Manifold
}

func Found(
	m Manifold,
) Manifold {
	return &found{Manifold: m}
}

func (f *found) ResolveArrow(
	ctx context.Context,
	namespace domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	return f.ResolveFoundArrow(ctx, namespace)
}

func (f *found) ResolveArrowAtCommit(
	ctx context.Context,
	ns domain.Namespace,
	ref string,
	commit string,
) (*domain.Arrow, []byte, string, error) {
	return arrowAtCommit(ctx, ns, ref, commit, f.ResolveFoundArrow)
}

func (m *manifold) ResolveFoundArrow(
	ctx context.Context,
	namespace domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	rawFilesOnly := *m
	rawFilesOnly.rsv = m.rsv.RawFilesOnly()
	return rawFilesOnly.ResolveArrow(ctx, namespace)
}
