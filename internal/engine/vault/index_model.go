package vault

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/index"
)

type (
	IndexMeta  = index.Meta
	IndexRow   = index.Row
	IndexQuery = index.Query
)

func IndexMetaOf(
	arrow domain.Arrow,
) IndexMeta {
	return index.MetaOf(arrow)
}
