package extension

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func AcceptedRows(
	ctx context.Context,
	manifests Manifests,
	parents []domain.Arrow,
	rows []vault.IndexRow,
) []vault.IndexRow {
	return slices.DeleteFunc(slices.Clone(rows), func(row vault.IndexRow) bool {
		extension, held := manifests.HeldManifest(ctx, row.Namespace.WithRef(row.Ref))
		return !held || !isAccepted(parents, *extension)
	})
}

func isAccepted(
	parents []domain.Arrow,
	extension domain.Arrow,
) bool {
	return len(extensionfit.ClosestFit(parents, extension, domain.CurrentOS())) == 0
}
