package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockArrow_KnowsNoRepository(
	t *testing.T,
) {
	arrows, err := (&mocks.MockArrow{}).ListRepository(context.Background(), "github.com/u/r")

	require.NoError(t, err)
	assert.Empty(t, arrows)
}
