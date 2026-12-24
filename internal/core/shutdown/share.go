package shutdown

import "context"

func Share(
	ctx context.Context,
	parts int,
) (context.Context, context.CancelFunc) {
	share := shareOf(ctx, parts)
	if share == unbounded {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, share)
}
