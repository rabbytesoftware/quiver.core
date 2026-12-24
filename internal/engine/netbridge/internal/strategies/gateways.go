package strategies

import (
	"context"
	"slices"
	"sync"
)

type gateways struct {
	search         func(ctx context.Context) ([]internetGateway, error)
	localIPs       func() ([]string, error)
	mu             sync.Mutex
	latest         internetGateway
	doubted        bool
	silentButFound bool
}

func newGateways(
	search func(ctx context.Context) ([]internetGateway, error),
	localIPs func() ([]string, error),
) *gateways {
	return &gateways{search: search, localIPs: localIPs}
}

func (g *gateways) known(
	ctx context.Context,
) (internetGateway, error) {
	ips, err := g.localIPs()
	if err != nil {
		return internetGateway{}, err
	}
	latest, isKept := g.kept(ips)
	if isKept {
		return latest, nil
	}
	return g.find(ctx, ips)
}

func (g *gateways) again(
	ctx context.Context,
) (internetGateway, error) {
	ips, err := g.localIPs()
	if err != nil {
		return internetGateway{}, err
	}
	return g.find(ctx, ips)
}

func (g *gateways) kept(
	ips []string,
) (internetGateway, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.latest, !g.doubted && slices.Contains(ips, g.latest.network.client)
}

func (g *gateways) find(
	ctx context.Context,
	ips []string,
) (internetGateway, error) {
	found, err := g.search(ctx)
	if err != nil {
		return internetGateway{}, err
	}
	if len(found) == 0 {
		return internetGateway{}, ErrNoIGD
	}
	next := found[0]
	if !slices.Contains(ips, next.network.client) {
		next.network.client = ips[0]
	}
	g.keep(next)
	return next, nil
}

func (g *gateways) keep(
	next internetGateway,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.silentButFound = g.doubted && next.network == g.latest.network
	g.latest = next
	g.doubted = false
}

func (g *gateways) doubt(
	silent internetGateway,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if silent != g.latest || g.silentButFound {
		return
	}
	g.doubted = true
}
