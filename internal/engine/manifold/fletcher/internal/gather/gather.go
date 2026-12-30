package gather

import (
	"context"
	"fmt"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/media"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
)

type sources struct {
	picks     map[domain.OS]picker.Pick
	page      repoPage
	pageErr   error
	readme    []byte
	readmeErr error
	icon      string
	avatar    string
}

func (d *drafter) gather(
	ctx context.Context,
	host hosts.Host,
	ns domain.Namespace,
	tag string,
) (sources, error) {
	picks, err := d.pickAll(ctx, host, ns, tag)
	if err != nil {
		return sources{}, err
	}

	src := sources{picks: picks}
	var asked sync.WaitGroup
	asked.Go(func() { src.page, src.pageErr = d.repoPage(ctx, host, ns) })
	asked.Go(func() { src.readme, src.readmeErr = fetchReadme(ctx, d.fetch.document, host, ns, tag) })
	asked.Go(func() {
		src.icon = media.ProbeIcon(ctx, d.fetch.prefixOf(maxProbeBytes), host, ns, d.iconRefs(ctx, host, ns, tag))
	})
	asked.Go(func() { src.avatar = media.ProbeAvatar(ctx, d.fetch.prefixOf(maxProbeBytes), host, ns) })
	asked.Wait()

	return src, src.firstError(ns)
}

func (d *drafter) iconRefs(
	ctx context.Context,
	host hosts.Host,
	ns domain.Namespace,
	tag string,
) []string {
	branch, _, err := d.releases.DefaultBranch(ctx, ns.BareNamespace())
	if err != nil {
		return append([]string{tag}, host.DefaultBranches()...)
	}
	return []string{tag, branch}
}

func (s sources) products() []string {
	products := []string{}
	for _, platform := range domain.AllOS() {
		products = append(products, s.picks[platform].Product, s.picks[platform].Asset.Name)
	}
	return products
}

func (s sources) firstError(
	ns domain.Namespace,
) error {
	if s.pageErr != nil {
		return fmt.Errorf("fletcher: repo page %s: %w", ns, s.pageErr)
	}
	if s.readmeErr != nil {
		return fmt.Errorf("fletcher: readme %s: %w", ns, s.readmeErr)
	}
	return nil
}
