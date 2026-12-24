package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockRuntime_SettlesNothing(
	t *testing.T,
) {
	assert.NoError(t, (&mocks.MockRuntime{}).SettleDepSync(context.Background(), "github.com/u/r@stable", nil))
}
