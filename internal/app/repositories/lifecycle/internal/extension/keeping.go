package extension

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type keeping struct {
	arrow   Arrow
	runtime Runtime
	graph   Graph
	hasJob  HasJobFn
}

func (k *keeping) MarkParent(
	ctx context.Context,
	extension domain.Namespace,
) error {
	parent, linked, err := k.graph.ParentOf(ctx, extension)
	if err != nil || !linked {
		return err
	}
	if err := k.arrow.MarkUserInstalled(ctx, parent); err != nil {
		return fmt.Errorf("mark %s as wanted: %w", parent, err)
	}
	return nil
}

func (k *keeping) NeedsParent(
	ctx context.Context,
	parent domain.Namespace,
) (bool, error) {
	linked, err := k.graph.ExtensionsOf(ctx, parent)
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
	state, err := k.runtime.GetState(ctx, extension)
	if err != nil {
		return false, fmt.Errorf("get state of %s: %w", extension, err)
	}
	if isUsableSoon(state) {
		return true, nil
	}
	return k.hasJob(ctx, extension)
}
