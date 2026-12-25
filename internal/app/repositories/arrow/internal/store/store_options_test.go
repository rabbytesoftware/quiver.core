package store

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestResolveOptions_None_ReportsToNobody(
	t *testing.T,
) {
	assert.Nil(t, resolveOptions(nil).onRefreshed)
}

func TestResolveOptions_AppliesThemInOrder(
	t *testing.T,
) {
	var reported []string
	first := WithRefreshed(func(
		domain.Arrow,
	) {
		reported = append(reported, "first")
	})
	second := WithRefreshed(func(
		domain.Arrow,
	) {
		reported = append(reported, "second")
	})

	resolveOptions([]Option{first, second}).onRefreshed(domain.Arrow{})

	assert.Equal(t, []string{"second"}, reported)
}
