package order

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func needsInstall(
	state domain.ArrowState,
) bool {
	return !state.IsInstalled()
}

func needsFiles(
	state domain.ArrowState,
) bool {
	return state == "" || state == domain.ArrowStateAbsent || state == domain.ArrowStateRemoved
}

func NeedsInstall(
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
	wanted func(
		state domain.ArrowState,
	) bool,
) (bool, error) {
	state, err := runtime.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("get state: %w", err)
	}
	return wanted(state), nil
}

func isCatalogued(
	ctx context.Context,
	arrow Arrow,
	declared domain.Namespace,
) (bool, error) {
	if declared.Ref() == "" {
		return false, nil
	}
	exists, err := arrow.Exists(ctx, declared)
	if err != nil {
		return false, fmt.Errorf("check dep %s: %w", declared, err)
	}
	return exists, nil
}
