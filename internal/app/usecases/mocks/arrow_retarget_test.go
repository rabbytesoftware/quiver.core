package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockArrow_Retarget_AcceptsAnySwitch(
	t *testing.T,
) {
	arrow := &mocks.MockArrow{}

	err := arrow.Retarget(context.Background(), "github.com/u/r@stable", "github.com/u/r@nightly", models.Release{})

	assert.NoError(t, err)
}
