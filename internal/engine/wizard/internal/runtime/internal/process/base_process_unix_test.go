//go:build darwin || linux

package process

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

const stepPatience = time.Minute

func TestNew_CannotBeRecognised_EndsWhatItStartedToo(
	t *testing.T,
) {
	config := shell("(echo up; exec sleep 300) & wait")
	printed, output, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = printed.Close() }()
	blind := func(int) (domainRuntime.ProcessID, error) {
		_, readErr := io.ReadFull(printed, make([]byte, len("up\n")))
		return domainRuntime.ProcessID{}, errors.Join(os.ErrPermission, readErr)
	}

	_, err = printing(t.Context(), config, output, blind)
	require.NoError(t, output.Close())
	rest, readErr := io.ReadAll(printed)

	require.ErrorIs(t, err, os.ErrPermission)
	require.NoError(t, readErr)
	assert.Empty(t, rest)
}

func neverOutOfPatience(
	process domainRuntime.Process,
) program.Program {
	return program.New(proclist.New(), func(
		every time.Duration,
	) (<-chan time.Time, func()) {
		if every == stepPatience {
			return nil, func() {}
		}
		return ticked(every)
	}, process)
}

type step struct {
	context.Context
	once sync.Once
	over chan struct{}
}

func newStep(
	t *testing.T,
) *step {
	t.Helper()
	return &step{Context: t.Context(), over: make(chan struct{})}
}

func (s *step) runOut() {
	s.once.Do(func() { close(s.over) })
}

func (s *step) Done() <-chan struct{} {
	return s.over
}

func (s *step) Err() error {
	select {
	case <-s.over:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func leavesOneThatAnswers(
	t *testing.T,
) (config *models.Config, answers func()) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "answer")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	door, err := os.OpenFile(path, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = door.Close() })
	question := path + ".question"
	require.NoError(t, syscall.Mkfifo(question, 0o600))
	asked, err := os.OpenFile(question, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = asked.Close() })

	config = shell("(read line < '" + question + "'; echo here > '" + path + "') & exit 7")
	return config, func() {
		_, err := io.WriteString(asked, "still there?\n")
		require.NoError(t, err)
		line, err := bufio.NewReader(door).ReadString('\n')
		require.NoError(t, err)
		assert.Equal(t, "here\n", line)
	}
}

func startStep(
	t *testing.T,
	ctx context.Context,
	config *models.Config,
	open Open,
) Process {
	t.Helper()
	config.Patience = stepPatience
	proc, err := New(ctx, config, proclist.New().Identify, open, testGrace)
	require.NoError(t, err)
	return proc
}

func nobodyIsLeft(
	t *testing.T,
	proc Process,
) {
	t.Helper()
	assert.NoError(t, open(startedOf(proc)).AwaitEnd(t.Context(), 0))
}

func TestWait_AStepsPatienceRunsOut_GoesOnAndLeavesTheOther(
	t *testing.T,
) {
	config, answers := leavesOneThatAnswers(t)
	proc := startStep(t, t.Context(), config, open)

	require.NoError(t, proc.Wait(t.Context(), func(domainRuntime.Process) {}))

	assert.Equal(t, 7, proc.ExitCode())
	require.Len(t, leftOf(proc), 1)
	assert.True(t, proclist.New().IsRunning(leftOf(proc)[0]))
	answers()
}

func TestWait_TheListStillShowsTheFirstWhoseEndWasTold_OnlyTheOtherIsLeft(
	t *testing.T,
) {
	config, answers := leavesOneThatAnswers(t)
	proc := startStep(t, t.Context(), config, openLagging)

	require.NoError(t, proc.Wait(t.Context(), tellNobody))

	assert.Equal(t, 7, proc.ExitCode())
	require.Len(t, leftOf(proc), 1)
	assert.NotEqual(t, startedOf(proc).ProcessID, leftOf(proc)[0])
	answers()
}

func TestWait_TheOtherEndsWithinTheStepsPatience_IsWaitedFor(
	t *testing.T,
) {
	config, door := leavesOneThatWaits(t)
	proc := startStep(t, t.Context(), config, neverOutOfPatience)

	require.NoError(t, proc.Wait(t.Context(), func(domainRuntime.Process) {
		_, err := io.WriteString(door, "go\n")
		require.NoError(t, err)
	}))

	assert.Equal(t, 7, proc.ExitCode())
	nobodyIsLeft(t, proc)
}

func TestWait_TheStepsTimeRunsOutWhileOnlyTheOtherRuns_IsNoFailure(
	t *testing.T,
) {
	config, answers := leavesOneThatAnswers(t)
	ctx := newStep(t)
	proc := startStep(t, ctx, config, neverOutOfPatience)

	require.NoError(t, proc.Wait(ctx, func(domainRuntime.Process) { ctx.runOut() }))

	assert.Equal(t, 7, proc.ExitCode())
	answers()
}

func TestWait_TheStepsTimeRunsOutBeforeTheFirstHasEnded_EndsAll(
	t *testing.T,
) {
	ctx := newStep(t)
	proc := startStep(t, ctx, longRunning(), neverOutOfPatience)

	ctx.runOut()

	require.ErrorIs(t, proc.Wait(ctx, unmoved(t)), context.DeadlineExceeded)
	nobodyIsLeft(t, proc)
}

func TestWait_CancelledWithinTheStepsPatience_EndsTheOther(
	t *testing.T,
) {
	config, _ := leavesOneThatWaits(t)
	ctx, cancel := context.WithCancel(t.Context())
	proc := startStep(t, ctx, config, neverOutOfPatience)

	require.ErrorIs(t, proc.Wait(ctx, func(domainRuntime.Process) { cancel() }), context.Canceled)

	nobodyIsLeft(t, proc)
}

func TestWait_CoreEndsWithinTheStepsPatience_IsNoFailureAndLeavesTheOther(
	t *testing.T,
) {
	config, answers := leavesOneThatAnswers(t)
	ctx, cancel := context.WithCancelCause(t.Context())
	proc := startStep(t, ctx, config, neverOutOfPatience)

	require.NoError(t, proc.Wait(ctx, func(
		domainRuntime.Process,
	) {
		cancel(shutdown.ErrEnding)
	}))

	assert.Equal(t, 7, proc.ExitCode())
	assert.Len(t, leftOf(proc), 1)
	answers()
}

func TestWait_CoreEndsBeforeTheFirstHasEnded_EndsAll(
	t *testing.T,
) {
	ctx, cancel := context.WithCancelCause(t.Context())
	proc := startStep(t, ctx, longRunning(), neverOutOfPatience)

	cancel(shutdown.ErrEnding)

	require.ErrorIs(t, proc.Wait(ctx, unmoved(t)), context.Canceled)
	assert.Empty(t, leftOf(proc))
	nobodyIsLeft(t, proc)
}

func openSlowToDie(
	process domainRuntime.Process,
) program.Program {
	return mocks.SlowToDie{Program: neverOutOfPatience(process), Process: process.ProcessID}
}

func TestWait_KilledButStillDying_IsNotLeft(
	t *testing.T,
) {
	ctx, cancel := context.WithCancelCause(t.Context())
	proc := startStep(t, ctx, longRunning(), openSlowToDie)

	cancel(shutdown.ErrEnding)

	require.ErrorIs(t, proc.Wait(ctx, unmoved(t)), context.Canceled)
	assert.Empty(t, leftOf(proc))
	nobodyIsLeft(t, proc)
}

func TestWait_TheOtherIsApart_HoldsNothing(
	t *testing.T,
) {
	config, answers := leavesOneThatAnswers(t)
	config.IsApart = func(proclist.Entry) bool { return true }
	proc := startStep(t, t.Context(), config, neverOutOfPatience)

	require.NoError(t, proc.Wait(t.Context(), unmoved(t)))

	assert.Len(t, leftOf(proc), 1, "it still holds the file it prints to")
	answers()
}
