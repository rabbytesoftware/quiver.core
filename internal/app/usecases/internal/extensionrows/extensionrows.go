package extensionrows

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func ExtensionRows(
	ctx context.Context,
	manifests Manifests,
	parent domain.Namespace,
	rows []vault.IndexRow,
) ([]vault.IndexRow, error) {
	parents, err := manifests.ParentVersions(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", parent, err)
	}
	return slices.DeleteFunc(slices.Clone(rows), func(row vault.IndexRow) bool {
		return !isAccepted(ctx, manifests, parents, row)
	}), nil
}

func isAccepted(
	ctx context.Context,
	manifests Manifests,
	parents []domain.Arrow,
	row vault.IndexRow,
) bool {
	extension, held := manifests.HeldManifest(ctx, row.Namespace.WithRef(row.Ref))
	if !held {
		return false
	}
	return len(extensionfit.ClosestFit(parents, *extension, domain.CurrentOS())) == 0
}
