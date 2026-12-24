package hold_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestNeeds_CoverWhatWasAddedUntilItIsDropped(
	t *testing.T,
) {
	needs := hold.NewNeeds()

	drop := needs.Add([]domain.Namespace{stable, other.BareNamespace()})
	dropAgain := needs.Add([]domain.Namespace{stable})

	assert.True(t, needs.Cover(stable))
	assert.True(t, needs.Cover(other))
	assert.False(t, needs.Cover(nightly))

	drop()
	assert.True(t, needs.Cover(stable))
	assert.False(t, needs.Cover(other))

	dropAgain()
	assert.False(t, needs.Cover(stable))
}
