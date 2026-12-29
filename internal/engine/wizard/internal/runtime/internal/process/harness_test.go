package process

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

const testGrace = time.Hour

func start(
	ctx context.Context,
	config *models.Config,
) (Process, error) {
	return New(ctx, config, proclist.New().Identify, open, testGrace)
}

func startedOf(
	proc Process,
) domainRuntime.Process {
	return proc.(*baseProcess).started
}

func open(
	process domainRuntime.Process,
) program.Program {
	return program.New(proclist.New(), ticked, process)
}

func ticked(
	every time.Duration,
) (<-chan time.Time, func()) {
	if every == testGrace {
		return nil, func() {}
	}
	ticks := make(chan time.Time)
	close(ticks)
	return ticks, func() {}
}

func unmoved(
	t *testing.T,
) func(
	process domainRuntime.Process,
) {
	t.Helper()
	return func(
		process domainRuntime.Process,
	) {
		t.Errorf("the program went on as %d", process.PID)
	}
}

func printedBy(
	t *testing.T,
	config *models.Config,
) (string, int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "printed.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)

	proc, err := printing(t.Context(), config, file, proclist.New().Identify)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.NoError(t, proc.Wait(t.Context(), unmoved(t)))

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

func longRunning() *models.Config {
	if runtime.GOOS == "windows" {
		return shell("ping -n 300 127.0.0.1 > nul")
	}
	return shell("sleep 300")
}

func endingWith(
	t *testing.T,
	cause error,
) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cause)
	return mocks.QuietlyOver{Context: ctx}
}

func printing(
	ctx context.Context,
	config *models.Config,
	output *os.File,
	identify Identify,
) (Process, error) {
	proc := newBaseProcess(ctx, config, open, testGrace)
	proc.cmd.Stdout, proc.cmd.Stderr = output, output
	return proc, proc.start(ctx, identify)
}

func leftOf(
	proc Process,
) []domainRuntime.ProcessID {
	p := proc.(*baseProcess)
	select {
	case <-p.done:
		return p.left
	default:
		all := p.openKnown(p.latest())
		all.Look()
		return all.Present()
	}
}
