package netbridge_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func TestPortTakenError_NamesThePort(
	t *testing.T,
) {
	taken := &netbridge.PortTakenError{Name: "GAME_PORT", Number: 25565}

	assert.EqualError(t, taken, "netbridge: port 25565 is already in use, so GAME_PORT can't have it")
}
