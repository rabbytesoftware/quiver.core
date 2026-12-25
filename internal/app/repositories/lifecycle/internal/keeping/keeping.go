package keeping

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping struct {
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
) *Keeping {
	return &Keeping{marker: marker, states: states, kinship: kinship, hasJob: hasJob}
}

func (k *Keeping) MarkParent(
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

func (k *Keeping) IsWanted(
	ctx context.Context,
	arrow domain.Arrow,
) (bool, error) {
	if arrow.UserInstalled {
		return true, nil
	}
	needed, err := k.NeedsParent(ctx, arrow.Namespace)
	if err != nil {
		return false, fmt.Errorf("which extensions need %s: %w", arrow.Namespace, err)
	}
	return needed, nil
}

func (k *Keeping) NeedsParent(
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

func (k *Keeping) isHereOrComing(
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
