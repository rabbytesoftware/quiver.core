package manifest_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func TestCacheable(
	t *testing.T,
) {
	arrow := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Maps"}}

	got := manifest.Cacheable(arrow, []byte("raw"), "ARROW.md")

	assert.Equal(t, vault.ManifestFile{Content: []byte("raw"), Filename: "ARROW.md", Meta: new(vault.IndexMetaOf(*arrow))}, got)
}
