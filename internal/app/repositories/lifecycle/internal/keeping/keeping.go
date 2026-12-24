package keeping

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping interface {
	MarkParent(
		ctx context.Context,
		extension domain.Namespace,
	) error
	NeedsParent(
		ctx context.Context,
		parent domain.Namespace,
	) (bool, error)
}

type keeping struct {
	marker  Marker
	states  States
	kinship Kinship
	hasJob  HasJobFn
}

func New(
	marker Marker,
	states States,
	kinship Kinship,
	hasJob HasJobFn,
) Keeping {
	return &keeping{marker: marker, states: states, kinship: kinship, hasJob: hasJob}
}

func (k *keeping) MarkParent(
	ctx context.Context,
	extension domain.Namespace,
) error {
	parent, linked, err := k.kinship.ParentOf(ctx, extension)
	if err != nil || !linked {
		return err
	}
	if err := k.marker.MarkUserInstalled(ctx, parent); err != nil {
		return fmt.Errorf("mark %s as wanted: %w", parent, err)
	}
	return nil
}

func (k *keeping) NeedsParent(
	ctx context.Context,
	parent domain.Namespace,
) (bool, error) {
	linked, err := k.kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return false, err
	}
	for _, extension := range linked {
		needs, err := k.isHereOrComing(ctx, extension)
		if err != nil || needs {
			return needs, err
		}
	}
	return false, nil
}

func (k *keeping) isHereOrComing(
	ctx context.Context,
	extension domain.Namespace,
) (bool, error) {
	state, err := k.states.GetState(ctx, extension)
	if err != nil {
		return false, fmt.Errorf("get state of %s: %w", extension, err)
	}
	if state.StaysInstalled() {
		return true, nil
	}
	return k.hasJob(ctx, extension)
}
