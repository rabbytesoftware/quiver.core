package process

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/browser"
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
	return New(ctx, config, domainRuntime.Family{}, proclist.New().Identify, open, testGrace)
}

func startedOf(
	proc Process,
) domainRuntime.Process {
	return proc.(*baseProcess).started
}

func open(
	process domainRuntime.Process,
) program.Program {
	return program.New(proclist.New(), browser.New(), ticked, process)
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
	return func(process domainRuntime.Process) { t.Errorf("the program went on as %d", process.PID) }
}

func printedBy(
	t *testing.T,
	config *models.Config,
) (string, int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "printed.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	config.Output = file

	proc, err := start(t.Context(), config)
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
	proc := newBaseProcess(t.Context(), config, open, testGrace)
	proc.cmd.Stdin = said
	require.NoError(t, proc.start(t.Context(), proclist.New().Identify))

	require.NoError(t, file.Close())
	require.NoError(t, said.Close())
	_, err = io.WriteString(say, "after the handle was closed")
	require.NoError(t, err)
	require.NoError(t, say.Close())
	require.NoError(t, proc.Wait(context.Background(), unmoved(t)))

	printed, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(printed), "after the handle was closed")
}

func TestOutput_NoFile_RunsAllTheSame(
	t *testing.T,
) {
	proc, err := start(t.Context(), shell("echo dropped"))
	require.NoError(t, err)

	require.NoError(t, proc.Wait(t.Context(), unmoved(t)))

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

func longRunning() *models.Config {
	if runtime.GOOS == "windows" {
		return shell("ping -n 300 127.0.0.1 > nul")
	}
	return shell("sleep 300")
}

func TestIdentity_IsTheProcessThatWasStarted(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := start(ctx, longRunning())
	require.NoError(t, err)

	assert.Equal(t, stillGoing, proc.ExitCode())
	assert.True(t, proclist.New().IsRunning(startedOf(proc).ProcessID))

	cancel()
	<-proc.Done()
	assert.False(t, proclist.New().IsRunning(startedOf(proc).ProcessID))
}

func TestWait_CancelledContextReturnsOnlyOnceTheProcessIsGone(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := start(ctx, longRunning())
	require.NoError(t, err)

	cancel()
	require.ErrorIs(t, proc.Wait(ctx, unmoved(t)), context.Canceled)

	assert.False(t, proclist.New().IsRunning(startedOf(proc).ProcessID))
}

func TestNew_WhatCannotStart_SaysSo(
	t *testing.T,
) {
	_, err := start(t.Context(), &models.Config{})
	require.ErrorIs(t, err, models.ErrEmptyCommand)

	_, err = start(t.Context(), models.NewConfig([]string{filepath.Join(t.TempDir(), "missing")}))
	assert.ErrorContains(t, err, "process: start")
}

func TestNew_CannotBeRecognised_DoesNotStayRunning(
	t *testing.T,
) {
	list := proclist.New()
	var started domainRuntime.ProcessID
	blind := func(
		pid int,
	) (domainRuntime.ProcessID, error) {
		started, _ = list.Identify(pid)
		return domainRuntime.ProcessID{}, os.ErrPermission
	}

	_, err := New(t.Context(), longRunning(), domainRuntime.Family{}, blind, open, testGrace)

	require.ErrorIs(t, err, os.ErrPermission)
	require.True(t, started.IsIdentified())
	assert.False(t, list.IsRunning(started))
}

func unrecognised(
	int,
) (domainRuntime.ProcessID, error) {
	return domainRuntime.ProcessID{}, os.ErrPermission
}

func unrecorded(
	domainRuntime.Process,
) error {
	return os.ErrClosed
}

func TestNew_NotKnownYet_NeverRan(
	t *testing.T,
) {
	tests := map[string]struct {
		identify Identify
		record   func(
			process domainRuntime.Process,
		) error
		want error
	}{
		"it can't be recognised": {unrecognised, unrecorded, os.ErrPermission},
		"it can't be recorded":   {proclist.New().Identify, unrecorded, os.ErrClosed},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			mark := filepath.Join(t.TempDir(), "mark")
			config := shell("echo ran > " + mark)
			config.Record = tc.record

			_, err := New(t.Context(), config, domainRuntime.Family{}, tc.identify, open, testGrace)

			require.ErrorIs(t, err, tc.want)
			assert.NotContains(t, err.Error(), "process: end")
			assert.NoFileExists(t, mark)
		})
	}
}

const coreEnv = "QUIVER_PROCESS_CORE"

func TestCore(
	t *testing.T,
) {
	if os.Getenv(coreEnv) == "" {
		t.Skip("runs only as the child of TestNew_CoreIsKilledBeforeTheNumberIsRecorded_NobodyIsLeft")
	}
	config := shell("echo ran")
	config.Output = os.Stdout
	config.Record = func(
		domainRuntime.Process,
	) error {
		_, err := os.Stdout.WriteString("held\n")
		require.NoError(t, err)
		_, err = io.Copy(io.Discard, os.Stdin)
		return err
	}
	_, err := start(t.Context(), config)
	require.NoError(t, err)
}

func TestNew_CoreIsKilledBeforeTheNumberIsRecorded_NobodyIsLeft(
	t *testing.T,
) {
	core := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCore$")
	core.Env = append(os.Environ(), coreEnv+"=1")
	_, err := core.StdinPipe()
	require.NoError(t, err)
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })
	core.Stdout = writer
	require.NoError(t, core.Start())
	require.NoError(t, writer.Close())
	printed := bufio.NewReader(reader)
	line, err := printed.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "held\n", line)

	require.NoError(t, core.Process.Kill())
	require.Error(t, core.Wait())

	rest, err := io.ReadAll(printed)
	require.NoError(t, err)
	assert.Empty(t, string(rest))
}

func TestNew_CancelledWhileItCannotBeRecognised_Returns(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	asked := make(chan struct{})
	proc := newBaseProcess(ctx, longRunning(), open, testGrace)
	kill := proc.cmd.Cancel
	proc.cmd.Cancel = func() error {
		close(asked)
		return kill()
	}
	blind := func(
		int,
	) (domainRuntime.ProcessID, error) {
		cancel()
		<-asked
		return domainRuntime.ProcessID{}, os.ErrPermission
	}

	assert.ErrorIs(t, proc.start(ctx, blind), os.ErrPermission)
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

func overAlready() *baseProcess {
	over := make(chan struct{})
	close(over)
	return &baseProcess{done: over, grace: testGrace}
}

func TestWait_ItsEndIsSeenBeforeItsTime_SaysWhetherWeEndedIt(
	t *testing.T,
) {
	tests := map[string]struct {
		cause    error
		isKilled bool
		want     error
	}{
		"Core ends and killed it":        {shutdown.ErrEnding, true, context.Canceled},
		"Core ends and it went on":       {shutdown.ErrEnding, false, nil},
		"a person cancelled":             {context.Canceled, true, context.Canceled},
		"a person cancelled as it ended": {context.Canceled, false, context.Canceled},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ended := overAlready()
			ended.isKilled.Store(tc.isKilled)

			assert.Equal(t, tc.want, ended.Wait(endingWith(t, tc.cause), unmoved(t)))
		})
	}
}

func TestWait_NobodyEndedIt_IsNoFailure(
	t *testing.T,
) {
	assert.NoError(t, overAlready().Wait(t.Context(), unmoved(t)))
}

func TestLeft_ItCannotBeKilled_NamesIt(
	t *testing.T,
) {
	started := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 7, Birth: "born"}}}
	stubborn := &baseProcess{open: openUndying, current: started, done: make(chan struct{})}

	assert.Equal(t, []domainRuntime.ProcessID{started.ProcessID}, stubborn.Left())
}

func openUndying(
	process domainRuntime.Process,
) program.Program {
	return mocks.Undying{Program: open(process), Process: process.ProcessID}
}

func TestWait_OneCannotBeKilled_IsLeftInTheEnd(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := New(ctx, longRunning(), domainRuntime.Family{}, proclist.New().Identify, openUndying, testGrace)
	require.NoError(t, err)

	cancel()
	require.ErrorIs(t, proc.Wait(ctx, unmoved(t)), context.Canceled)

	<-proc.Done()
	assert.Equal(t, []domainRuntime.ProcessID{startedOf(proc).ProcessID}, proc.Left())
}

func TestNoteKilled_CoreEnds_LeavesAloneOnlyWhatOutlivedTheFirst(
	t *testing.T,
) {
	over, running := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$"), startEcho(t)
	require.NoError(t, over.Start())
	t.Cleanup(func() { _ = over.Wait() })
	require.NoError(t, awaitFirst(over.Process.Pid))
	tests := map[string]struct {
		pid         int
		isFirstOver bool
		want        bool
	}{
		"the first one runs":                {running, false, true},
		"the first one is over":             {running, true, false},
		"nobody has noticed yet that it is": {over.Process.Pid, false, false},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			process := &baseProcess{patience: time.Minute, isFirstOver: tc.isFirstOver}
			process.started.PID = tc.pid

			process.noteKilled(endingWith(t, shutdown.ErrEnding))

			assert.Equal(t, tc.want, process.isKilled.Load())
		})
	}
}

func startEcho(
	t *testing.T,
) int {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestEcho$")
	cmd.Env = append(os.Environ(), echoEnv+"=1")
	_, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = errors.Join(cmd.Process.Kill(), cmd.Wait()) })
	return cmd.Process.Pid
}

func TestKill_CannotBeSignalled_SaysSo(
	t *testing.T,
) {
	known := make(chan struct{})
	close(known)
	refusing := &baseProcess{cmd: exec.CommandContext(t.Context(), "app"), known: known, open: func(
		domainRuntime.Process,
	) program.Program {
		return refused{}
	}}
	refusing.current.PID = 7
	logged, before := &bytes.Buffer{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })

	assert.ErrorIs(t, refusing.kill(t.Context()), os.ErrPermission)
	assert.Contains(t, logged.String(), `pid=7 program=app err="process: end 7: permission denied"`)
}

type refused struct {
	program.Program
}

func (refused) Signal(
	context.Context,
	domainstep.SignalKind,
) error {
	return os.ErrPermission
}

func TestEnvMapToSlice_NamesEveryVariable(
	t *testing.T,
) {
	assert.ElementsMatch(t, []string{"A=1", "B=two words"}, envMapToSlice(map[string]string{"A": "1", "B": "two words"}))
	assert.Empty(t, envMapToSlice(nil))
}
