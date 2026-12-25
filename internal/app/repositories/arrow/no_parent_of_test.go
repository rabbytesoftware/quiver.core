package arrow

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoParentOf(
	t *testing.T,
) {
	parent, linked, err := noParentOf(t.Context(), "github.com/acme/maps@stable")

	require.NoError(t, err)
	assert.Empty(t, parent)
	assert.False(t, linked)
}
