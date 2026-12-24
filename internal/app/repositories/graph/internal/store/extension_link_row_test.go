package store_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
)

func TestExtensionLinkRow_HasATableOfItsOwn(
	t *testing.T,
) {
	assert.NotEqual(t, store.DepEdgeRow{}.TableName(), store.ExtensionLinkRow{}.TableName())
}
