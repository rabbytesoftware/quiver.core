package manifest

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func Cacheable(
	arrow *domain.Arrow,
	raw []byte,
	filename string,
) vault.ManifestFile {
	return vault.ManifestFile{Content: raw, Filename: filename, Meta: new(vault.IndexMetaOf(*arrow))}
}
