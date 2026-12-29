package netbridge

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

type candidates []strategies.Strategy

func (c candidates) answering(
	ctx context.Context,
) []strategies.Strategy {
	return slices.DeleteFunc(slices.Clone(c), func(s strategies.Strategy) bool { return !probeStrategy(ctx, s) })
}

func probeStrategy(
	ctx context.Context,
	s strategies.Strategy,
) bool {
	ctx, cancel := context.WithTimeout(ctx, strategyProbeTimeout)
	defer cancel()
	return s.Available(ctx)
}
