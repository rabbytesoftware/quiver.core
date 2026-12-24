package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestMockRuntime_SettlesNothing(
	t *testing.T,
) {
	assert.NoError(t, (&mocks.MockRuntime{}).SettleDepSync(context.Background(), "github.com/u/r@stable", domainRuntime.DepSyncInfo{}))
}
