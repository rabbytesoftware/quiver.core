package discovery

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery/internal/extensiontopic"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
)

func (d *discovery) DiscoverExtensions(
	ctx context.Context,
	q ExtensionQuery,
	emit func(Result),
) (Outcome, error) {
	versions, err := d.library(ctx, q.Parent)
	if err != nil {
		return Outcome{}, fmt.Errorf("discovery: versions of %s: %w", q.Parent, err)
	}
	candidates, outcomes := d.runSearch(ctx, provider.SearchRequest{
		Text:   q.Text,
		Topics: []string{extensiontopic.ExtensionTopic(q.Parent)},
		Limit:  d.limit,
	}, PassTagged)
	unique := dedupe(candidates)

	accepted := 0
	d.verify(ctx, unique, func(result Result) {
		if !q.accepts(versions, result.Arrow) {
			return
		}
		accepted++
		emit(result)
	})
	return Outcome{Found: len(unique), Verified: accepted, Skipped: len(unique) - accepted, Providers: outcomes}, nil
}

func (q ExtensionQuery) accepts(
	versions []domain.Arrow,
	extension domain.Arrow,
) bool {
	isAskedFor := extension.Extends != nil && extension.Extends.Arrow == q.Parent &&
		(q.Type == "" || extension.Extends.Type == q.Type)
	extension.Resolved.Ref = extension.Namespace.Ref()
	return isAskedFor && len(manifold.ExtensionFit(versions, q.Parent, extension, domain.CurrentOS())) == 0
}
