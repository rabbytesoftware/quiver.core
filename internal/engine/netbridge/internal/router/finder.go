package router

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

const wholeNetwork = "network"

type finder struct {
	discover  func(ctx context.Context) []strategies.Strategy
	searching turn.Turn[string]
	mu        sync.Mutex
	latest    found
}

func newFinder(
	discover func(ctx context.Context) []strategies.Strategy,
) *finder {
	return &finder{discover: discover, searching: turn.New[string]()}
}

func (f *finder) known() found {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.latest
}

func (f *finder) again(
	ctx context.Context,
	seen found,
) found {
	done, err := f.searching.Take(ctx, wholeNetwork)
	if err != nil {
		return found{}
	}
	defer done()
	latest := f.known()
	if latest.search != seen.search {
		return latest
	}
	next := found{strategies: f.discover(ctx), search: seen.search + 1}
	if ctx.Err() == nil {
		f.keep(next)
	}
	return next
}

func (f *finder) keep(
	next found,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.latest = next
}
