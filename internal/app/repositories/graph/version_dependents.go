package graph

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) versionDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]store.DepEdgeRow, error) {
	bare := ns.BareNamespace()
	rows, err := g.edgeStore.EdgesToBare(ctx, bare.String())
	if err != nil {
		return nil, fmt.Errorf("dependents of %s: %w", ns, err)
	}
	if ns.Ref() == "" || len(rows) == 0 {
		return rows, nil
	}
	used, err := g.catalogued(ctx, bare)
	if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
		return nil, fmt.Errorf("dependents of %s: the version in use: %w", ns, err)
	}
	return slices.DeleteFunc(rows, func(row store.DepEdgeRow) bool {
		return !namesVersion(row, ns.Ref(), used.Ref())
	}), nil
}

func namesVersion(
	row store.DepEdgeRow,
	ref string,
	used string,
) bool {
	if row.ToVersion != "" {
		return strings.EqualFold(row.ToVersion, ref)
	}
	return used == "" || strings.EqualFold(used, ref)
}
