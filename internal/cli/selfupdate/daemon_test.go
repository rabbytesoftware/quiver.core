package selfupdate

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const waitsEnv = "QUIVER_SELFUPDATE_WAITS"

func TestDaemon_EndEndsTheProgramItStarted(
	t *testing.T,
) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestDaemon_WaitsToBeEnded$")
	cmd.Env = append(os.Environ(), waitsEnv+"=1")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	defer func() { _ = stdin.Close() }()
	require.NoError(t, cmd.Start())
	d := daemon{process: cmd.Process}

	assert.Equal(t, cmd.Process.Pid, d.PID())
	d.End(time.Minute)

	assert.ErrorIs(t, cmd.Process.Signal(os.Kill), os.ErrProcessDone)
}

func TestDaemon_WaitsToBeEnded(
	t *testing.T,
) {
	if os.Getenv(waitsEnv) == "" {
		t.Skip("only runs as the daemon another test ends")
	}
	_, _ = os.Stdin.Read(make([]byte, 1))
}
