package later

import "context"

type turn struct{}

func withTurn(
	ctx context.Context,
) context.Context {
	return context.WithValue(ctx, turn{}, true)
}

func WithoutTurn(
	ctx context.Context,
) context.Context {
	return context.WithValue(ctx, turn{}, false)
}

func HoldsTurn(
	ctx context.Context,
) bool {
	return ctx.Value(turn{}) == true
}
