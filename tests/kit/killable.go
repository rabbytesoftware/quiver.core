//go:build integration

package kit

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	killableHomeEnv = "QUIVER_KIT_KILLABLE_HOME"
	killableReady   = "killable daemon listens on "
)

type Killable struct {
	cmd        *exec.Cmd
	socketPath string
	states     *stateWatcher
}

func ServeKillable(
	s *IntegrationSuite,
	opts ...EnvOption,
) {
	home := os.Getenv(killableHomeEnv)
	if home == "" {
		s.T().Skip("only runs as the daemon another test kills")
	}
	env := s.NewEnvWithHome(home, append(opts, WithNetbridge(&mocks.Netbridge{}))...)
	fmt.Println(killableReady + env.socketPath)
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func StartKillable(
	t *testing.T,
	test string,
	home string,
) *Killable {
	t.Helper()
	temp := ShortTempDir(t)
	cmd := exec.Command(os.Args[0], "-test.run", test)
	cmd.Env = append(os.Environ(), killableHomeEnv+"="+home, "TMPDIR="+temp, "TMP="+temp, "TEMP="+temp)
	cmd.Stderr = os.Stderr
	_, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())

	k := &Killable{cmd: cmd}
	t.Cleanup(k.Kill)
	k.socketPath = readySocket(t, stdout)
	k.states = newStateWatcher(t, "http://localhost", k.socketPath)
	return k
}

func ShortTempDir(
	t *testing.T,
) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "qvk-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func readySocket(
	t *testing.T,
	stdout io.Reader,
) string {
	t.Helper()
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		if path, ok := strings.CutPrefix(lines.Text(), killableReady); ok {
			return path
		}
	}
	require.Fail(t, "the daemon to kill never started")
	return ""
}

func (k *Killable) Kill() {
	if k.cmd.ProcessState != nil {
		return
	}
	_ = k.cmd.Process.Kill()
	_ = k.cmd.Wait()
	if k.states != nil {
		k.states.close()
	}
}

func (k *Killable) TypedClient(
	t *testing.T,
) *TypedClient {
	return newTypedClient(t, "http://localhost", k.socketPath, k.states)
}

func (k *Killable) WaitForState(
	t *testing.T,
	ns string,
	want domain.ArrowState,
	timeout time.Duration,
) {
	t.Helper()
	k.states.WaitFor(t, ns, want, timeout)
}

func (k *Killable) CLIClient(
	t *testing.T,
) *client.Client {
	t.Helper()
	connected, err := client.New("unix://" + k.socketPath)
	require.NoError(t, err)
	return connected
}
