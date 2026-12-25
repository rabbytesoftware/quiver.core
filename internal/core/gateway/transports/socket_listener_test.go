package transports_test

import (
	"net"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway/transports"
)

func TestSocketListener_Close_RemovesFile(
	t *testing.T,
) {
	path := tempSocketPath(t)

	transport := transports.NewSocket(path)

	ln, err := transport.Listen()
	require.NoError(t, err)

	require.NoError(t, ln.Close())

	_, err = os.Stat(path)
	assert.True(t, os.IsNotExist(err), "socket file should be removed after Close")
}

func TestSocketListener_Close_LeavesAnotherListenersSocketAlone(
	t *testing.T,
) {
	path := tempSocketPath(t)

	transport := transports.NewSocket(path)

	loser, err := transport.Listen()
	require.NoError(t, err, "the loser must bind successfully to reproduce the race: only its Close, afterwards, is the hazard")
	require.NoError(t, os.Remove(path))
	winner, err := net.Listen("unix", path)
	require.NoError(t, err)
	defer winner.Close()

	require.NoError(t, loser.Close(), "the loser's own Close must still report success")

	conn, err := net.Dial("unix", path)
	require.NoError(t, err, "the winner's socket must still be dialable after the loser's Close ran")
	conn.Close()
}

func TestSocketListener_Close_LetsGoOfTheClaim(
	t *testing.T,
) {
	path := tempSocketPath(t)
	ln, err := transports.NewSocket(path).Listen()
	require.NoError(t, err)

	_, err = filelock.TryHold(path + ".lock")
	require.ErrorIs(t, err, filelock.ErrHeld)
	require.NoError(t, ln.Close())

	claim, err := filelock.TryHold(path + ".lock")
	require.NoError(t, err)
	assert.NoError(t, claim.Close())
}
