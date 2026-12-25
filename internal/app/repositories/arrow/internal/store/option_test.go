package store

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestWithRefreshed_ReportsToTheGivenFunction(
	t *testing.T,
) {
	var reported []domain.Arrow
	var o storeOptions
	fresh := domain.Arrow{Namespace: "github.com/user/pkg@v1.0.0"}

	WithRefreshed(func(
		arrow domain.Arrow,
	) {
		reported = append(reported, arrow)
	})(&o)
	o.onRefreshed(fresh)

	assert.Equal(t, []domain.Arrow{fresh}, reported)
}
