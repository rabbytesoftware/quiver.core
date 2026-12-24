package familylinks

import (
	"context"
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type FamilyLinks interface {
	arrow.Links

	Set(
		links arrow.Links,
	)
}

type familyLinks struct {
	links atomic.Pointer[arrow.Links]
}

func New() FamilyLinks {
	return &familyLinks{}
}

func (f *familyLinks) Set(
	links arrow.Links,
) {
	f.links.Store(&links)
}

func (f *familyLinks) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	links := f.links.Load()
	if links == nil {
		return "", false, nil
	}
	return (*links).ParentOf(ctx, extension)
}

func (f *familyLinks) ExtensionsOf(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	links := f.links.Load()
	if links == nil {
		return nil, nil
	}
	return (*links).ExtensionsOf(ctx, parent)
}
