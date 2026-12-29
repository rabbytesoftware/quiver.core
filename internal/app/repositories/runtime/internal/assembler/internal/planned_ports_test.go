package assemblerinternal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestPlannedPorts_ReservesNothingAndNamesWhatItWouldReserve(
	t *testing.T,
) {
	held := &mocks.Netbridge{}
	require.NoError(t, held.Reserve(t.Context(), "app", []netbridge.PortRequest{{Name: "GAME_PORT", Preferred: 25565}}))
	planned := &plannedPorts{held: held}

	require.NoError(t, planned.Reserve(t.Context(), "app", []netbridge.PortRequest{
		{Name: "GAME_PORT", Preferred: 25565, Chosen: 7001},
		{Name: "BACKUP_PORT", Preferred: 7000},
	}))

	ports, err := planned.Ports(t.Context(), "app")
	require.NoError(t, err)
	assert.Equal(t, []netbridge.ReservedPort{
		{Name: "GAME_PORT", Number: 25565},
		{Name: "GAME_PORT", Number: 7001},
		{Name: "BACKUP_PORT", Number: 7000},
	}, ports)
	assert.Len(t, held.Requests(), 1)
}

func TestPlannedPorts_AsksTheOnesItStandsFor(
	t *testing.T,
) {
	held := &mocks.Netbridge{Taken: []int{7001}, PortsErr: assert.AnError}
	planned := &plannedPorts{held: held}

	_, err := planned.Ports(t.Context(), "app")
	require.ErrorIs(t, err, assert.AnError)

	held.PortsErr = nil
	taken := []netbridge.PortRequest{{Name: "GAME_PORT", Chosen: 7001}}
	require.Error(t, planned.CheckNumbers(t.Context(), "app", taken))
}
