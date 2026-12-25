package mocks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockLifecycle_Remove(
	t *testing.T,
) {
	broken := errors.New("disk full")
	failing := &mocks.MockLifecycle{RemoveFn: func(context.Context, domain.Namespace) error { return broken }}

	assert.NoError(t, (&mocks.MockLifecycle{}).Remove(context.Background(), "github.com/u/r@stable"))
	assert.ErrorIs(t, failing.Remove(context.Background(), "github.com/u/r@stable"), broken)
}
