package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockArrow_Retarget_AcceptsAnySwitch(
	t *testing.T,
) {
	arrow := &mocks.MockArrow{}

	err := arrow.Retarget(context.Background(), "github.com/u/r@stable", "github.com/u/r@nightly", domain.Available{})

	assert.NoError(t, err)
}
