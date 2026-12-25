package extension_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type index struct {
	rows  []vault.IndexRow
	err   error
	asked vault.IndexQuery
}

func (i *index) SearchArrows(
	_ context.Context,
	q vault.IndexQuery,
) ([]vault.IndexRow, error) {
	i.asked = q
	return i.rows, i.err
}
