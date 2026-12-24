package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestOrNoPorts_KeepsTheOnesItIsGiven(
	t *testing.T,
) {
	given := &mocks.Netbridge{}

	assert.Same(t, given, orNoPorts(given))
}

func TestNoPorts_HoldNothingAndOpenNothing(
	t *testing.T,
) {
	none := orNoPorts(nil)

	require.NoError(t, none.Reserve(t.Context(), "owner", []netbridge.PortRequest{{Name: "GAME_PORT"}}))
	require.NoError(t, none.Expose(t.Context(), "owner", []string{"GAME_PORT"}))
	require.NoError(t, none.Release(t.Context(), "owner"))
	none.StartRenewal(t.Context())
	require.NoError(t, none.StopRenewal(t.Context()))
	reserved, err := none.Ports(t.Context(), "owner")

	require.NoError(t, err)
	assert.Empty(t, reserved)
	assert.False(t, none.Forwards())
}
