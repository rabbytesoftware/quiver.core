package wizard

import (
	"context"
	"slices"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func admitted(
	caller context.Context,
	req RunRequest,
	run func(
		ctx context.Context,
	),
) func(
	ctx context.Context,
) {
	if EndsWithCore(req) {
		return run
	}
	return func(
		context.Context,
	) {
		go outlive(caller, run)
	}
}

func EndsWithCore(
	req RunRequest,
) bool {
	return req.Beside || IsOneShotMethod(req.Method) || slices.ContainsFunc(req.Steps, domainstep.OpensSurface)
}

func outlive(
	ctx context.Context,
	run func(
		ctx context.Context,
	),
) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	run(ctx)
}
