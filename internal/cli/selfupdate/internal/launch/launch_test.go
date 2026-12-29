package launch

import (
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const waitsEnv = "QUIVER_SELFUPDATE_WAITS"

func TestProcess_EndEndsTheProgramItStarted(
	t *testing.T,
) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestProcess_WaitsToBeEnded$")
	cmd.Env = append(os.Environ(), waitsEnv+"=1")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	defer func() { _ = stdin.Close() }()
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	p := process{Process: cmd.Process}

	assert.Equal(t, cmd.Process.Pid, p.PID())
	p.End(time.Minute)

	require.NoError(t, stdin.Close())
	said, err := io.ReadAll(stdout)
	require.NoError(t, err)
	assert.Empty(t, string(said), "it went on until its input ended")
}

func TestProcess_WaitsToBeEnded(
	t *testing.T,
) {
	if os.Getenv(waitsEnv) == "" {
		t.Skip("only runs as the program another test ends")
	}
	_, _ = os.Stdin.Read(make([]byte, 1))
	_, _ = os.Stdout.WriteString("my input ended")
}
