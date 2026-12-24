package later

import "context"

type turn struct{}

func withTurn(
	ctx context.Context,
) context.Context {
	return context.WithValue(ctx, turn{}, true)
}

func HoldsTurn(
	ctx context.Context,
) bool {
	return ctx.Value(turn{}) != nil
}
