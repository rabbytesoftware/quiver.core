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
	found          []internetGateway
	kept           network
	doubted        []network
	silentButFound []network
}

func newGateways(
	search func(ctx context.Context) ([]internetGateway, error),
	localIPs func() ([]string, error),
) *gateways {
	return &gateways{search: search, localIPs: localIPs}
}

func (g *gateways) known(
	ctx context.Context,
	madeAt network,
) (internetGateway, error) {
	ips, err := g.localIPs()
	if err != nil {
		return internetGateway{}, err
	}
	known, isKnown := g.withoutSearch(ips, madeAt)
	if isKnown {
		return known, nil
	}
	return g.find(ctx, ips, madeAt)
}

func (g *gateways) again(
	ctx context.Context,
) error {
	ips, err := g.localIPs()
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.silentButFound = nil
	g.mu.Unlock()
	_, err = g.find(ctx, ips, network{})
	return err
}

func (g *gateways) withoutSearch(
	ips []string,
	madeAt network,
) (internetGateway, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	reachable := slices.DeleteFunc(slices.Clone(g.found), func(gateway internetGateway) bool {
		return !slices.Contains(ips, gateway.network.client)
	})
	if len(g.doubted) > 0 || len(reachable) == 0 {
		return internetGateway{}, false
	}
	return firstOn([]network{madeAt, g.kept}, reachable), true
}

func (g *gateways) find(
	ctx context.Context,
	ips []string,
	madeAt network,
) (internetGateway, error) {
	answered, err := g.search(ctx)
	if err != nil {
		return internetGateway{}, err
	}
	if len(answered) == 0 {
		return internetGateway{}, ErrNoIGD
	}
	found := slices.Clone(answered)
	for i, gateway := range found {
		found[i].network.client = seenAs(ips, gateway.network.client)
	}
	return g.keep(found, madeAt), nil
}

func seenAs(
	ips []string,
	client string,
) string {
	if slices.Contains(ips, client) {
		return client
	}
	return ips[0]
}

func (g *gateways) keep(
	found []internetGateway,
	madeAt network,
) internetGateway {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.silentButFound = slices.DeleteFunc(append(g.silentButFound, g.doubted...), func(silent network) bool {
		return indexOn(silent, found) < 0
	})
	g.doubted = nil
	g.found = found
	g.kept = firstOn([]network{g.kept}, found).network
	return firstOn([]network{madeAt, g.kept}, found)
}

func firstOn(
	preferred []network,
	among []internetGateway,
) internetGateway {
	for _, on := range preferred {
		at := indexOn(on, among)
		if at >= 0 {
			return among[at]
		}
	}
	return among[0]
}

func indexOn(
	on network,
	among []internetGateway,
) int {
	return slices.IndexFunc(among, func(gateway internetGateway) bool { return gateway.network == on })
}

func (g *gateways) doubt(
	silent internetGateway,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !slices.Contains(g.found, silent) || slices.Contains(g.silentButFound, silent.network) {
		return
	}
	g.doubted = append(g.doubted, silent.network)
}

func (g *gateways) letGo(
	refusing internetGateway,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.kept == refusing.network {
		g.kept = network{}
	}
}
