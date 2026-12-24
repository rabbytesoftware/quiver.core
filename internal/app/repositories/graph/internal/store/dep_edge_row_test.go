package store_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
)

func TestDepEdgeRow_TableName(
	t *testing.T,
) {
	assert.Equal(t, "graph_dep_edges", store.DepEdgeRow{}.TableName())
}
