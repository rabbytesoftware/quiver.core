package strategies

import (
	"context"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
)

const wholeNetwork = "network"

type gateways struct {
	search         func(ctx context.Context) ([]internetGateway, error)
	localIPs       func() ([]string, error)
	searching      turn.Turn[string]
	mu             sync.Mutex
	searches       int
	failure        error
	found          []internetGateway
	kept           network
	doubted        []network
	silentButFound []network
}

func newGateways(
	search func(ctx context.Context) ([]internetGateway, error),
	localIPs func() ([]string, error),
) *gateways {
	return &gateways{search: search, localIPs: localIPs, searching: turn.New[string]()}
}

func (g *gateways) known(
	ctx context.Context,
	madeAt network,
) (internetGateway, error) {
	ips, err := g.localIPs()
	if err != nil {
		return internetGateway{}, err
	}
	seen, _ := g.lastSearch()
	if g.mustSearch(ips) {
		err = g.find(ctx, ips, seen)
	}
	if err != nil {
		return internetGateway{}, err
	}
	return g.choose(ips, madeAt), nil
}

func (g *gateways) again(
	ctx context.Context,
) error {
	ips, err := g.localIPs()
	if err != nil {
		return err
	}
	return g.find(ctx, ips, g.startAfresh())
}

func (g *gateways) startAfresh() (searches int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.silentButFound = nil
	return g.searches
}

func (g *gateways) lastSearch() (searches int, failure error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.searches, g.failure
}

func (g *gateways) mustSearch(
	ips []string,
) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.doubted) > 0 || len(reachableFrom(ips, g.found)) == 0
}

func (g *gateways) choose(
	ips []string,
	madeAt network,
) internetGateway {
	g.mu.Lock()
	defer g.mu.Unlock()
	reachable := reachableFrom(ips, g.found)
	if len(reachable) == 0 {
		reachable = g.found
	}
	at := indexOn(madeAt, reachable)
	if at >= 0 {
		return reachable[at]
	}
	return firstOn(g.kept, g.answering(reachable))
}

func reachableFrom(
	ips []string,
	found []internetGateway,
) []internetGateway {
	return slices.DeleteFunc(slices.Clone(found), func(gateway internetGateway) bool {
		return !slices.Contains(ips, gateway.network.client)
	})
}

func (g *gateways) find(
	ctx context.Context,
	ips []string,
	seen int,
) error {
	done, err := g.searching.Take(ctx, wholeNetwork)
	if err != nil {
		return err
	}
	defer done()
	searches, failure := g.lastSearch()
	if searches != seen {
		return failure
	}
	found, err := g.search(ctx)
	if err == nil && len(found) == 0 {
		err = ErrNoIGD
	}
	if err != nil && ctx.Err() != nil {
		return err
	}
	g.keep(seenFrom(ips, found), err)
	return err
}

func seenFrom(
	ips []string,
	found []internetGateway,
) []internetGateway {
	seen := slices.Clone(found)
	for i, gateway := range seen {
		seen[i].network.client = seenAs(ips, gateway.network.client)
	}
	return seen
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
	failure error,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.searches++
	g.failure = failure
	if failure != nil {
		return
	}
	g.silentButFound = slices.DeleteFunc(append(g.silentButFound, g.doubted...), func(silent network) bool {
		return indexOn(silent, found) < 0
	})
	g.doubted = nil
	g.found = found
	g.kept = firstOn(g.kept, g.answering(found)).network
}

func (g *gateways) answering(
	among []internetGateway,
) []internetGateway {
	answering := slices.DeleteFunc(slices.Clone(among), func(gateway internetGateway) bool {
		return slices.Contains(g.silentButFound, gateway.network)
	})
	if len(answering) == 0 {
		return among
	}
	return answering
}

func firstOn(
	preferred network,
	among []internetGateway,
) internetGateway {
	at := indexOn(preferred, among)
	if at < 0 {
		return among[0]
	}
	return among[at]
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
	isKnown := slices.Contains(g.doubted, silent.network) || slices.Contains(g.silentButFound, silent.network)
	if isKnown || !slices.Contains(g.found, silent) {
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
