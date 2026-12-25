package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockLifecycle_RetireLeft(
	t *testing.T,
) {
	assert.NotPanics(t, func() { (&mocks.MockLifecycle{}).RetireLeft(context.Background()) })
}
