package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func TestMockArrow_KnowsNoUsage(
	t *testing.T,
) {
	arrow := &mocks.MockArrow{}

	usage, err := arrow.MeasureUsage(context.Background(), "github.com/u/r@stable")

	require.NoError(t, err)
	assert.Equal(t, diskusage.Usage{}, usage)
	assert.NoError(t, arrow.RecordUsage(context.Background(), "github.com/u/r@stable"))
}
