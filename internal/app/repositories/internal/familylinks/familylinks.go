package familylinks

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type FamilyLinks interface {
	arrow.Links

	Set(
		kin Kin,
		states States,
	)
}

type familyLinks struct {
	known atomic.Pointer[known]
}

func New() FamilyLinks {
	return &familyLinks{}
}

func (f *familyLinks) Set(
	kin Kin,
	states States,
) {
	f.known.Store(&known{kin: kin, states: states})
}

func (f *familyLinks) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	family := f.known.Load()
	if family == nil {
		return "", false, nil
	}
	return family.kin.ParentOf(ctx, extension)
}

func (f *familyLinks) ExtensionsOf(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	family := f.known.Load()
	if family == nil {
		return nil, nil
	}
	return family.kin.ExtensionsOf(ctx, parent)
}

func (f *familyLinks) StaysInstalled(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	family := f.known.Load()
	if family == nil {
		return false, nil
	}
	state, err := family.states.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("get state of %s: %w", ns, err)
	}
	return state.StaysInstalled(), nil
}
