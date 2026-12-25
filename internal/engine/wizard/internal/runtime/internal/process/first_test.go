package process

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/browser"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

func numbered(
	t *testing.T,
	pid int,
) *os.Process {
	t.Helper()
	process, err := os.FindProcess(pid)
	if err != nil {
		return &os.Process{Pid: pid}
	}
	return process
}

func startOver(
	t *testing.T,
) int {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Wait() })
	require.NoError(t, awaitFirst(cmd.Process.Pid))
	return cmd.Process.Pid
}

func startEcho(
	t *testing.T,
) int {
	t.Helper()
	pid, _ := startEchoUntil(t)
	return pid
}

func startEchoUntil(
	t *testing.T,
) (pid int, leave func() error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestEcho$")
	cmd.Env = append(os.Environ(), echoEnv+"=1")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = errors.Join(cmd.Process.Kill(), cmd.Wait()) })
	return cmd.Process.Pid, stdin.Close
}

func TestEndsByItself_NotWhenWeEndedIt(
	t *testing.T,
) {
	running, over, goesOn := startEcho(t), startOver(t), startEcho(t)
	require.NoError(t, endAlone(numbered(t, running)))
	if err := endAlone(numbered(t, over)); err != nil {
		require.True(t, hasEnded(over), "Windows ends nobody who has ended")
	}
	tests := map[string]struct {
		pid      int
		patience time.Duration
		want     bool
	}{
		"we ended it":                 {running, testGrace, false},
		"it had ended before":         {over, testGrace, true},
		"it goes on":                  {goesOn, 0, false},
		"it is nobody we can ask for": {-1, testGrace, false},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, endsByItself(tc.pid, tc.patience))
		})
	}
}

func TestEndFirstAlone_ItEndedByItselfBeforeTheSignal_TheOthersGoOn(
	t *testing.T,
) {
	tests := map[string]struct {
		pid  int
		want bool
	}{
		"it ended by itself":  {startOver(t), false},
		"our signal ended it": {startEcho(t), true},
		"nobody can say":      {1 << 30, true},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			process := &baseProcess{grace: testGrace, endAlone: endAlone, cmd: &exec.Cmd{Process: numbered(t, tc.pid)}}
			process.started.PID = tc.pid
			process.isKilled.Store(true)

			process.endFirstAlone(t.Context())

			assert.Equal(t, tc.want, process.isKilled.Load())
		})
	}
}

func TestEndFirstAlone_TheSystemRefuses_OnlyOneThatGoesOnIsKilledWithTheRest(
	t *testing.T,
) {
	leaving, leave := startEchoUntil(t)
	stays := func() error { return nil }

	assert.False(t, isKilledAfterRefusal(t, leaving, testGrace, leave), "it is on its way out")
	assert.True(t, isKilledAfterRefusal(t, startEcho(t), 0, stays), "it goes on")
}

func isKilledAfterRefusal(
	t *testing.T,
	pid int,
	grace time.Duration,
	meanwhile func() error,
) bool {
	t.Helper()
	process := &baseProcess{grace: grace, cmd: &exec.Cmd{Process: numbered(t, pid)}}
	process.started.PID = pid
	process.isKilled.Store(true)
	process.endAlone = func(
		*os.Process,
	) error {
		return errors.Join(os.ErrPermission, meanwhile())
	}

	process.endFirstAlone(t.Context())
	return process.isKilled.Load()
}

func TestNoteKilled_CoreEnds_LeavesAloneOnlyWhatOutlivedTheFirst(
	t *testing.T,
) {
	over, running := startOver(t), startEcho(t)
	tests := map[string]struct {
		pid         int
		isFirstOver bool
		want        bool
	}{
		"the first one runs":                {running, false, true},
		"the first one is over":             {running, true, false},
		"nobody has noticed yet that it is": {over, false, false},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			process := &baseProcess{patience: time.Minute, grace: testGrace, endAlone: endAlone, isFirstOver: tc.isFirstOver}
			process.cmd = &exec.Cmd{Process: numbered(t, tc.pid)}
			process.started.PID = tc.pid

			process.noteKilled(endingWith(t, shutdown.ErrEnding))

			assert.Equal(t, tc.want, process.isKilled.Load())
		})
	}
}

func TestWait_ItIsStillBeingKilled_IsNotThrough(
	t *testing.T,
) {
	waits := map[string]func(
		t *testing.T,
		p *baseProcess,
	){
		"who waits for the program": func(
			t *testing.T,
			p *baseProcess,
		) {
			_ = p.Wait(endingWith(t, shutdown.ErrEnding), unmoved(t))
		},
		"who leaves the first process": func(
			_ *testing.T,
			p *baseProcess,
		) {
			over := make(chan struct{})
			close(over)
			p.leaveFirst(over)
		},
	}
	for name, wait := range waits {
		t.Run(name, func(
			t *testing.T,
		) {
			synctest.Test(t, staysUntilKilled(wait))
		})
	}
}

func staysUntilKilled(
	wait func(
		t *testing.T,
		p *baseProcess,
	),
) func(
	t *testing.T,
) {
	return func(
		t *testing.T,
	) {
		killed := make(chan struct{})
		p := &baseProcess{await: exec.CommandContext(t.Context(), "app").Wait, open: openUndying, ended: killed, done: killed, unwatch: isUnderWay}
		through := make(chan struct{}, 1)
		go func() {
			wait(t, p)
			through <- struct{}{}
		}()
		synctest.Wait()
		require.Empty(t, through)

		close(killed)

		<-through
	}
}

func TestCollectFirst_ItIsStillThere_IsCollectedLaterAndHoldsNobodyUp(
	t *testing.T,
) {
	first := domainRuntime.ProcessID{PID: 7, Birth: "born"}
	reader, writer := io.Pipe()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	cmd.Stdin = reader
	collected := make(chan error, 1)
	p := &baseProcess{cmd: cmd, exitCode: stillGoing, left: []domainRuntime.ProcessID{first}}
	p.started.ProcessID = first
	p.await = func() error {
		err := cmd.Wait()
		collected <- err
		return err
	}
	unwatched := 0
	p.unwatch = func() bool {
		unwatched++
		return unwatched == 1
	}
	require.NoError(t, cmd.Start())

	p.collectFirst()

	assert.Empty(t, collected)
	assert.Equal(t, stillGoing, p.ExitCode())
	assert.Equal(t, 1, unwatched)
	require.NoError(t, writer.Close())
	require.NoError(t, <-collected)
	assert.True(t, cmd.ProcessState.Exited())
}

func openLagging(
	process domainRuntime.Process,
) program.Program {
	return program.New(mocks.Lagging{Proclist: proclist.New(), Shown: process.FirstOne()}, browser.New(), ticked, process)
}

func TestWait_TheListStillShowsTheFirstWhoseEndWasTold_ItIsOver(
	t *testing.T,
) {
	config := shell("exit 7")
	config.Patience = time.Minute
	proc, err := New(t.Context(), config, domainRuntime.Family{}, proclist.New().Identify, openLagging, testGrace)
	require.NoError(t, err)

	require.NoError(t, proc.Wait(t.Context(), unmoved(t)))

	assert.Equal(t, 7, proc.ExitCode())
	assert.Empty(t, proc.Left())
}

func TestLeaveFirst_ItsEndIsToldMeanwhile_IsCollectedAndNotLeft(
	t *testing.T,
) {
	first := domainRuntime.ProcessID{PID: startOver(t), Birth: "born"}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	require.NoError(t, cmd.Start())
	told := make(chan struct{})
	close(told)
	p := &baseProcess{cmd: cmd, await: cmd.Wait, exitCode: stillGoing}
	p.open = func(
		process domainRuntime.Process,
	) program.Program {
		return mocks.ToldMeanwhile{Program: openLagging(process), Tell: p.noteFirstOver}
	}
	p.started.ProcessID, p.current.ProcessID = first, first

	p.leaveFirst(told)

	assert.Equal(t, 0, p.ExitCode())
	assert.Empty(t, p.left)
}

func TestIsFirstGone_TheLookGivesUp_OnlyWhatWasToldCounts(
	t *testing.T,
) {
	tests := map[string]*baseProcess{
		"its end was told":    {open: openUndying, isFirstOver: true},
		"its end wasn't told": {open: openUndying},
	}
	for name, p := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			synctest.Test(t, givesUp(p))
		})
	}
}

func givesUp(
	p *baseProcess,
) func(
	t *testing.T,
) {
	return func(
		t *testing.T,
	) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		told, isGone := make(chan struct{}), make(chan bool, 1)
		go func() { isGone <- p.isFirstGone(ctx, told) }()
		synctest.Wait()

		close(told)

		assert.Equal(t, p.isFirstOver, <-isGone)
	}
}

func TestWait_ItsEndCannotBeWaitedFor_IsLookedFor(
	t *testing.T,
) {
	p := newBaseProcess(t.Context(), shell("exit 7"), open, testGrace)
	p.awaitFirst = func(
		int,
	) error {
		return os.ErrPermission
	}
	require.NoError(t, p.start(t.Context(), proclist.New().Identify))

	require.NoError(t, p.Wait(t.Context(), unmoved(t)))

	assert.Equal(t, 7, p.ExitCode())
	assert.Empty(t, p.Left())
	assert.False(t, p.isToldOver(), "nobody told it")
}

func isUnderWay() bool {
	return false
}
