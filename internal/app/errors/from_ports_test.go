package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func TestFromPorts(
	t *testing.T,
) {
	taken := netbridge.PortTakenError{Name: "GAME_PORT", Number: 25565}
	notClosed := netbridge.PortTakenError{Name: "GAME_PORT", Number: 25565, NotClosedYet: true}

	assert.Equal(t, apperrors.NewPortTaken("GAME_PORT", 25565), apperrors.FromPorts(fmt.Errorf("reserve: %w", &taken)))
	assert.Equal(t, apperrors.NewPortNotClosedYet("GAME_PORT", 25565), apperrors.FromPorts(&notClosed))
	require.ErrorIs(t, apperrors.FromPorts(&netbridge.InvalidNumberError{Name: "GAME_PORT", Value: "x"}), apperrors.ErrInvalidConfig)
	assert.Equal(t, assert.AnError, apperrors.FromPorts(assert.AnError))
	require.NoError(t, apperrors.FromPorts(nil))
}
