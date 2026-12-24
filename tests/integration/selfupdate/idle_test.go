//go:build integration && !windows

package selfupdate_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

func (d *daemon) pidFile() string {
	return filepath.Join(d.home, "quiver.pid")
}

func (d *daemon) recordPID(
	pid string,
) {
	d.t.Helper()
	require.NoError(d.t, os.WriteFile(d.pidFile(), []byte(pid), 0o600))
}

func (d *daemon) recordedPID() string {
	recorded, _ := os.ReadFile(d.pidFile()) // #nosec G304 -- a temp home this test owns
	return string(recorded)
}

func (d *daemon) holder() string {
	d.t.Helper()
	holder, err := os.ReadFile(filepath.Join(d.home, "state", "store", "core.lock")) // #nosec G304 -- a temp home this test owns
	require.NoError(d.t, err)
	return string(holder)
}

func (d *daemon) runCLI(
	args ...string,
) string {
	d.t.Helper()
	cmd := exec.CommandContext(d.t.Context(), d.self, args...) // #nosec G204 -- a build this test made
	cmd.Env = homeEnv(filepath.Dir(d.home))
	output, err := cmd.CombinedOutput()
	require.NoError(d.t, err, string(output))
	return string(output)
}

func (d *daemon) isGone() bool {
	return d.client().Health(context.Background()) != nil
}

func startStranger(
	t *testing.T,
) *exec.Cmd {
	t.Helper()
	stranger := exec.Command("sleep", "600")
	require.NoError(t, stranger.Start())
	t.Cleanup(func() {
		_ = stranger.Process.Kill()
		_ = stranger.Wait()
	})
	return stranger
}

func TestIdleCore_TheAppStartedIt_LivesOnBesideALeftOverNumber(
	t *testing.T,
) {
	d := startOldDaemon(t, buildBinaries(t))
	stranger := startStranger(t)
	d.recordPID(strconv.Itoa(stranger.Process.Pid))

	d.runCLI("arrow", "list")

	assert.NoFileExists(t, d.pidFile())
	assert.NoError(t, d.client().Health(t.Context()))
	assert.NoError(t, stranger.Process.Signal(syscall.Signal(0)))
}

func TestIdleCore_TheCLIStartedIt_IsEnded(
	t *testing.T,
) {
	bins := buildBinaries(t)
	d := startOldDaemon(t, bins)
	d.recordPID(d.holder())

	d.runCLI("arrow", "list")

	waitFor(t, d.done)
	assert.NoFileExists(t, d.pidFile())
}

func TestIdleCore_TheCLIBootsIt_NothingIsLeftBehind(
	t *testing.T,
) {
	d := startOldDaemon(t, buildBinaries(t))
	d.stop()
	waitFor(t, d.done)

	d.runCLI("arrow", "list")

	d.waitFor(time.Minute, "the Core of the CLI to end", func(*client.Client) bool { return d.isGone() })
	assert.NoFileExists(t, d.pidFile())
}

func TestIdleCore_NoneRuns_TheLeftOverNumberGoes(
	t *testing.T,
) {
	d := startOldDaemon(t, buildBinaries(t))
	d.stop()
	waitFor(t, d.done)
	stranger := startStranger(t)
	d.recordPID(strconv.Itoa(stranger.Process.Pid))

	said := d.runCLI("context", "list")

	assert.NotContains(t, said, "Core is running")
	assert.NoFileExists(t, d.pidFile())
	assert.NoError(t, stranger.Process.Signal(syscall.Signal(0)))
}

func TestIdleCore_ItDoesNotAnswer_IsNamedAndLeftAlone(
	t *testing.T,
) {
	d := startOldDaemon(t, buildBinaries(t))
	d.recordPID(d.holder())
	away := d.socket + ".away"
	require.NoError(t, os.Rename(d.socket, away))

	said := d.runCLI("context", "list")

	require.NoError(t, os.Rename(away, d.socket))
	assert.Contains(t, said, "Core is running but doesn't answer (process "+d.holder()+")")
	assert.FileExists(t, d.pidFile())
	assert.NoError(t, d.client().Health(t.Context()))
}

func TestIdleCore_AfterASelfUpdate_TheNewOneIsStillEnded(
	t *testing.T,
) {
	bins := buildBinaries(t)
	d := startOldDaemon(t, bins)
	old := d.holder()
	d.recordPID(old)
	triggerUpdate(t, d, releaseServer(t, bins.new))
	d.waitForBuild(120*time.Second, newVersion, newBuildID)
	d.waitFor(time.Minute, "the update to end", func(*client.Client) bool {
		return strings.Contains(d.selfLog(), "new daemon healthy")
	})
	require.NotEqual(t, old, d.recordedPID())
	require.Equal(t, d.holder(), d.recordedPID())

	d.runCLI("arrow", "list")

	d.waitFor(time.Minute, "the new Core to end", func(*client.Client) bool { return d.isGone() })
	assert.NoFileExists(t, d.pidFile())
}

func waitFor(
	t *testing.T,
	done <-chan struct{},
) {
	t.Helper()
	select {
	case <-done:
	case <-t.Context().Done():
		t.Fatal("it didn't end")
	}
}
