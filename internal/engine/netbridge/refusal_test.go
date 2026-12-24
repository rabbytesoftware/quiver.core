package netbridge_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
)

func serving(
	t *testing.T,
	own int,
	admin int,
) fixture {
	t.Helper()
	f := newFixture(t)
	f.reserve(t, game, tcp("GAME_PORT", own), tcp("ADMIN_PORT", admin))
	listenOn(t, own)
	listenOn(t, admin)
	return f
}

func TestCheckNumbers_ThatCanBeHad(
	t *testing.T,
) {
	free := freePorts(t, 3)
	own, admin, wanted := free[0], free[1], free[2]
	testCases := []struct {
		name     string
		requests []domainNetbridge.PortRequest
	}{
		{"a free one", []domainNetbridge.PortRequest{chosen("GAME_PORT", wanted)}},
		{"for a port that has none yet", []domainNetbridge.PortRequest{chosen("BACKUP_PORT", wanted)}},
		{"the one it has, on which its own program listens", []domainNetbridge.PortRequest{chosen("GAME_PORT", own)}},
		{"two that change places while its own program listens", []domainNetbridge.PortRequest{chosen("GAME_PORT", admin), chosen("ADMIN_PORT", own)}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := serving(t, own, admin)

			require.NoError(t, f.CheckNumbers(t.Context(), game, tc.requests))

			assert.ElementsMatch(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", own), reserved("ADMIN_PORT", admin)}, f.ports(t, game))
			assert.Empty(t, f.router.Asked())
		})
	}
}

func TestCheckNumbers_ThatCannotBeHad(
	t *testing.T,
) {
	free := freePorts(t, 4)
	own, admin, others, listened := free[0], free[1], free[2], free[3]
	listenOn(t, listened)
	for name, number := range map[string]int{"another arrow has it": others, "another name of the arrow keeps it": admin, "a program listens on it": listened} {
		t.Run(name, func(t *testing.T) {
			f := serving(t, own, admin)
			f.reserve(t, database, tcp("DATABASE_PORT", others))

			err := f.CheckNumbers(t.Context(), game, []domainNetbridge.PortRequest{chosen("GAME_PORT", number)})

			assert.Equal(t, &domainNetbridge.PortTakenError{Name: "GAME_PORT", Number: number}, takenIn(t, err))
			assert.ElementsMatch(t, []domainNetbridge.ReservedPort{reserved("GAME_PORT", own), reserved("ADMIN_PORT", admin)}, f.ports(t, game))
		})
	}
}

func TestCheckNumbers_OutOfRange(
	t *testing.T,
) {
	err := newFixture(t).CheckNumbers(t.Context(), game, []domainNetbridge.PortRequest{chosen("GAME_PORT", 70000)})

	require.ErrorIs(t, err, netbridge.ErrPortOutOfRange)
}
