package wizard

import (
	"io"
	"net"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const awaitsEnv = "QUIVER_WIZARD_AWAITS"

type awaiting struct {
	step     domainstep.RunStep
	listener net.Listener
}

func newAwaiting(
	t *testing.T,
) awaiting {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv(awaitsEnv, listener.Addr().String())
	program, err := os.Executable()
	require.NoError(t, err)
	return awaiting{step: domainstep.NewRunStep("wait", program, false, "", true), listener: listener}
}

func (a awaiting) started(
	t *testing.T,
) net.Conn {
	t.Helper()
	conn, err := a.listener.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func (a awaiting) release(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, a.started(t).Close())
}

func awaitRelease(
	address string,
) {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		os.Exit(1)
	}
	_, _ = io.Copy(io.Discard, conn)
}
