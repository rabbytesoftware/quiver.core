package deps

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func needsInstall(
	state domain.ArrowState,
) bool {
	return needsFiles(state) || state == domain.ArrowStateInstalling
}

func needsFiles(
	state domain.ArrowState,
) bool {
	return state == "" || state == domain.ArrowStateAbsent || state == domain.ArrowStateRemoved
}

func stateNeedsInstall(
	ctx context.Context,
	runtime Runtime,
	ns domain.Namespace,
) (bool, error) {
	return stateIs(ctx, runtime, ns, needsInstall)
}

func stateIs(
	ctx context.Context,
	runtime Runtime,
	ns domain.Namespace,
	wanted func(state domain.ArrowState) bool,
) (bool, error) {
	state, err := runtime.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("get state: %w", err)
	}
	return wanted(state), nil
}
