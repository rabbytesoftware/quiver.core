package usecases

import "context"

func whileRunning(
	core context.Context,
	request context.Context,
) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(request))
	stop := context.AfterFunc(core, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}
