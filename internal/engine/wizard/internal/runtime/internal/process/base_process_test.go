package process

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func printedBy(
	t *testing.T,
	config *models.Config,
) (string, int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "printed.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	config.Output = file

	proc, err := newProcess(t.Context(), config)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.NoError(t, proc.Wait(t.Context()))

	printed, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.ReplaceAll(string(printed), "\r\n", "\n"), proc.ExitCode()
}

func shell(
	command string,
) *models.Config {
	config := models.NewConfig([]string{command})
	config.ShellWrap = true
	return config
}

func TestOutput_BothStreams_LandInTheFile(
	t *testing.T,
) {
	printed, exit := printedBy(t, shell("(echo out) && (echo err)>&2 && exit 3"))

	assert.Equal(t, "out\nerr\n", printed)
	assert.Equal(t, 3, exit)
}

func TestOutput_ParentClosesItsHandle_ProgramKeepsWriting(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "printed.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	said, say, err := os.Pipe()
	require.NoError(t, err)
	config := models.NewConfig([]string{os.Args[0], "-test.run=^TestEcho$"})
	config.Output = file
	config.Env[echoEnv] = "1"
	base, err := newBaseProcess(t.Context(), config)
	require.NoError(t, err)
	base.cmd.Stdin = said
	require.NoError(t, base.startCommon())

	require.NoError(t, file.Close())
	require.NoError(t, said.Close())
	_, err = io.WriteString(say, "after the handle was closed")
	require.NoError(t, err)
	require.NoError(t, say.Close())
	require.NoError(t, base.Wait(context.Background()))

	printed, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(printed), "after the handle was closed")
}

func TestOutput_NoFile_RunsAllTheSame(
	t *testing.T,
) {
	proc, err := newProcess(t.Context(), shell("echo dropped"))
	require.NoError(t, err)

	require.NoError(t, proc.Wait(t.Context()))

	assert.Equal(t, 0, proc.ExitCode())
}

const echoEnv = "QUIVER_PROCESS_ECHO"

func TestEcho(
	t *testing.T,
) {
	if os.Getenv(echoEnv) == "" {
		t.Skip("runs only as the child of TestOutput_ParentClosesItsHandle_ProgramKeepsWriting")
	}
	_, err := io.Copy(os.Stdout, os.Stdin)
	require.NoError(t, err)
}

func TestPID_NotStarted_IsZero(
	t *testing.T,
) {
	base, err := newBaseProcess(t.Context(), models.NewConfig([]string{"app"}))

	require.NoError(t, err)
	assert.Zero(t, base.PID())
}

func longRunning() string {
	if runtime.GOOS == "windows" {
		return "ping -n 60 127.0.0.1 > nul"
	}
	return "sleep 60"
}

func TestWait_CancelledContextReturnsOnlyOnceTheProcessIsGone(
	t *testing.T,
) {
	config := models.NewConfig([]string{longRunning()})
	config.ShellWrap = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	proc, err := newProcess(ctx, config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}
	pid := proc.PID()

	cancel()
	if err := proc.Wait(ctx); err != context.Canceled {
		t.Fatalf("Wait() error = %v, want context.Canceled", err)
	}

	select {
	case <-proc.Done():
	default:
		t.Fatal("Wait() returned while the process was still running")
	}
	if isAlive(pid) {
		t.Fatalf("process %d still alive after Wait() returned", pid)
	}
}
