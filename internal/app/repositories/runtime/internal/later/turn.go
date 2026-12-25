package later

import (
	"context"
	"sync/atomic"
)

type turn struct {
	hasWritten atomic.Bool
}

func withTurn(
	ctx context.Context,
	own *turn,
) context.Context {
	return context.WithValue(ctx, turnKey{}, own)
}

func WithoutTurn(
	ctx context.Context,
) context.Context {
	return withTurn(ctx, nil)
}

func HoldsTurn(
	ctx context.Context,
) bool {
	return turnOf(ctx) != nil
}

func NoteWrite(
	ctx context.Context,
) {
	if own := turnOf(ctx); own != nil {
		own.hasWritten.Store(true)
	}
}

func turnOf(
	ctx context.Context,
) *turn {
	own, _ := ctx.Value(turnKey{}).(*turn)
	return own
}
