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
	err := fmt.Errorf("begin execution: %w", apperrors.NewPortTaken("GAME_PORT", 25565))

	require.ErrorIs(t, err, apperrors.ErrPortTaken)
	assert.Equal(t, description{
		code:     "port_taken",
		sentence: "port 25565 is already in use",
		detail:   map[string]any{"name": "GAME_PORT", "port": 25565},
	}, describe(err))
}
