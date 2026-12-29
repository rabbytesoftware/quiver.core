package netbridge_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func TestPortTakenError_NamesThePort(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		taken *netbridge.PortTakenError
		want  string
	}{
		{
			name:  "someone has it",
			taken: &netbridge.PortTakenError{Name: "GAME_PORT", Number: 25565},
			want:  "netbridge: port 25565 is already in use, so GAME_PORT can't have it",
		},
		{
			name:  "the router still has it open",
			taken: &netbridge.PortTakenError{Name: "GAME_PORT", Number: 25565, NotClosedYet: true},
			want:  "netbridge: the earlier opening of port 25565 isn't closed on the router yet, so GAME_PORT can't have it",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.EqualError(t, tc.taken, tc.want)
		})
	}
}
