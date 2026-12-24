package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestPortTakenError_NamesThePort(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		taken    *apperrors.PortTakenError
		sentence string
	}{
		{name: "someone has it", taken: apperrors.NewPortTaken("GAME_PORT", 25565), sentence: "port 25565 is already in use"},
		{
			name:     "the router still has it open",
			taken:    apperrors.NewPortNotClosedYet("GAME_PORT", 25565),
			sentence: "this arrow's earlier opening of port 25565 isn't closed on the router yet",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := fmt.Errorf("begin execution: %w", tc.taken)

			require.ErrorIs(t, err, apperrors.ErrPortTaken)
			assert.Equal(t, description{
				code:     "port_taken",
				sentence: tc.sentence,
				detail:   map[string]any{"name": "GAME_PORT", "port": 25565},
			}, describe(err))
		})
	}
}
