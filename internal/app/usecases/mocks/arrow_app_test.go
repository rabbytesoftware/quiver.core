package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockArrow_RecordsNoApp(
	t *testing.T,
) {
	require.NoError(t, (&mocks.MockArrow{}).RecordApp(context.Background(), "github.com/u/r@stable", new(true)))
}
