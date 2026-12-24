package deps

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func needsInstall(
	state domain.ArrowState,
) bool {
	return state == "" ||
		state == domain.ArrowStateAbsent ||
		state == domain.ArrowStateInstalling ||
		state == domain.ArrowStateRemoved
}

func stateNeedsInstall(
	ctx context.Context,
	runtime Runtime,
	ns domain.Namespace,
) (bool, error) {
	state, err := runtime.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("get state: %w", err)
	}
	return needsInstall(state), nil
}
