//go:build integration

package kit

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

const (
	daemonHomeEnv   = "QUIVER_KIT_DAEMON_HOME"
	daemonArrowsEnv = "QUIVER_KIT_DAEMON_ARROWS"
	socketLine      = "daemon socket: "
	manifestSuffix  = ".yaml"
)

type Daemon struct {
	*client.Client
	Kill func()
}

func RunDaemon(
	t *testing.T,
) {
	t.Helper()
	home, asked := os.LookupEnv(daemonHomeEnv)
	if !asked {
		t.Skip("only a test that kills a daemon runs this one")
	}
	env := BuildEnv(t, reposIn(t, os.Getenv(daemonArrowsEnv)), newFixtureRepos(), home)
	_, err := io.WriteString(os.Stdout, "\n"+socketLine+env.socketPath+"\n")
	require.NoError(t, err)
	_, err = io.Copy(io.Discard, os.Stdin)
	require.NoError(t, err)
}

func reposIn(
	t *testing.T,
	folder string,
) *FixtureRepos {
	t.Helper()
	manifests, err := filepath.Glob(filepath.Join(folder, "*"+manifestSuffix))
	require.NoError(t, err)
	repos := newFixtureRepos()
	for _, path := range manifests {
		manifest, err := os.ReadFile(path)
		require.NoError(t, err)
		repos.Set("quiver-test/"+strings.TrimSuffix(filepath.Base(path), manifestSuffix), buildSteadyRepo(t, manifest))
	}
	return repos
}

func StartDaemon(
	t *testing.T,
	home string,
	arrows string,
) *Daemon {
	t.Helper()
	temporary, err := os.MkdirTemp("", "qv")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(temporary)) })

	cmd := exec.Command(os.Args[0], "-test.run=^TestDaemon$")
	cmd.Env = append(os.Environ(), daemonHomeEnv+"="+home, daemonArrowsEnv+"="+arrows, "TMPDIR="+temporary)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})

	socket := socketOf(t, stdout)
	connected, err := client.New("unix://" + socket)
	require.NoError(t, err)
	return &Daemon{Client: connected, Kill: func() {
		require.NoError(t, cmd.Process.Kill())
		_ = cmd.Wait()
	}}
}

func socketOf(
	t *testing.T,
	output io.Reader,
) string {
	t.Helper()
	lines := bufio.NewScanner(output)
	for lines.Scan() {
		if socket, found := strings.CutPrefix(lines.Text(), socketLine); found {
			return socket
		}
	}
	require.FailNow(t, "the daemon ended before it listened")
	return ""
}
