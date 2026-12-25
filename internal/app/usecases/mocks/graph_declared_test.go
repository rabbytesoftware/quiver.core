package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockGraph_DeclaresNothing(
	t *testing.T,
) {
	assert.Empty(t, (&mocks.MockGraph{}).Declared(&domain.Arrow{}))
}
