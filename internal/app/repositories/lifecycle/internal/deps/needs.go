package deps

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (d *deps) Needs(
	ctx context.Context,
	ns domain.Namespace,
) []domain.Namespace {
	plan, err := d.graph.Resolve(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "dependencies: what an arrow needs is not known", "ns", ns, "err", err)
		return nil
	}
	needs := make([]domain.Namespace, len(plan))
	for i, entry := range plan {
		needs[i] = d.cataloguedOr(ctx, entry.Namespace)
	}
	return needs
}

func (o *installOrders) cataloguedOr(
	ctx context.Context,
	declared domain.Namespace,
) domain.Namespace {
	identity, err := o.arrow.ResolveCatalogued(ctx, declared)
	if err != nil {
		return declared
	}
	return identity
}
