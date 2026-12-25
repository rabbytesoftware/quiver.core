//go:build !windows

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	daemonRaceModeEnv = "QUIVER_TEST_DAEMON_RACE_MODE"
	daemonRaceHostEnv = "QUIVER_TEST_DAEMON_RACE_HOST"
	raceConfig        = "config:\n  recommendation:\n    enabled: false\n"
	raceLoserSays     = "quiver: internal: gateway: gateway: daemon already running\n"
)

type raceChild struct {
	cmd    *exec.Cmd
	stdout bytes.Buffer
	stderr bytes.Buffer
	err    error
}

func runDaemonRaceChild() {
	go endWithParent(os.Stdin)

	root := newRootCmd()
	root.SetArgs([]string{"daemon", "--host", os.Getenv(daemonRaceHostEnv)})

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "quiver:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func endWithParent(
	parent io.Reader,
) {
	_, _ = io.Copy(io.Discard, parent)
	os.Exit(1)
}

func startRaceChild(
	t *testing.T,
	home string,
	host string,
	ended chan<- *raceChild,
) *raceChild {
	t.Helper()

	self, err := os.Executable()
	require.NoError(t, err)

	child := &raceChild{cmd: exec.Command(self)}
	child.cmd.Env = append(os.Environ(),
		daemonRaceModeEnv+"=1",
		daemonRaceHostEnv+"="+host,
		"QUIVER_HOME="+home,
	)
	child.cmd.Stdout = &child.stdout
	child.cmd.Stderr = &child.stderr
	_, err = child.cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, child.cmd.Start())

	gone := make(chan struct{})
	go func() {
		child.err = child.cmd.Wait()
		close(gone)
		ended <- child
	}()
	t.Cleanup(func() {
		_ = child.cmd.Process.Kill()
		<-gone
	})
	return child
}

func raceSocket(
	t *testing.T,
) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "qv-race-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	return filepath.Join(dir, "s")
}

func TestDaemonRace_FirstBoot_LoserExitsCleanlyWithoutTouchingTheEventStore(
	t *testing.T,
) {
	home := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, "config.yaml"), []byte(raceConfig), 0o600))
	host := "unix://" + raceSocket(t)

	ended := make(chan *raceChild, 2)
	first := startRaceChild(t, home, host, ended)
	second := startRaceChild(t, home, host, ended)

	loser := <-ended
	winner := first
	if loser == first {
		winner = second
	}

	assert.Equal(t, 1, loser.cmd.ProcessState.ExitCode())
	assert.Equal(t, raceLoserSays, loser.stderr.String())
	assert.Empty(t, loser.stdout.String())

	require.NoError(t, winner.cmd.Process.Signal(syscall.SIGTERM), "the winner goes on as the daemon")
	<-ended
	assert.NoError(t, winner.err, "the winner ends cleanly: %s%s", winner.stdout.String(), winner.stderr.String())
}
