//go:build darwin || linux

package program_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

func TestAwaitEnd_FirstProcessIsGone_TheRestIsStillTheProgram(
	t *testing.T,
) {
	f := startFamily(t)
	going := f.openImpatient(f.parent)
	require.ErrorIs(t, going.AwaitEnd(t.Context(), patience), program.ErrStillRunning)

	f.leave()

	require.ErrorIs(t, going.AwaitEnd(t.Context(), patience), program.ErrStillRunning)
	assert.Equal(t, &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.child, Group: f.parent.PID, First: f.parent}}, left(going))

	again := program.New(f.list, nobodys{}, patiently, *left(going))
	require.NoError(t, again.Signal(t.Context(), domainstep.SignalKindGraceful))
	require.NoError(t, again.AwaitEnd(t.Context(), patience))
	f.requireAllGone(t)
}

func TestSignal_ProcessThatLeadsNoGroup_ReachesOnlyThatProcess(
	t *testing.T,
) {
	f := startFamily(t)

	require.NoError(t, f.open(f.child).Signal(t.Context(), domainstep.SignalKindGraceful))
	require.NoError(t, f.open(f.child).AwaitEnd(t.Context(), patience))

	assert.True(t, f.list.IsRunning(f.parent))
}

func TestSignal_IsNotInTheGroupItWasRecordedWith_ReachesOnlyThatProcess(
	t *testing.T,
) {
	f, stranger := startFamily(t), startFamily(t)
	moved := program.New(f.list, nobodys{}, patiently, domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.child, Group: stranger.parent.PID}})

	require.NoError(t, moved.Signal(t.Context(), domainstep.SignalKindKill))
	require.NoError(t, moved.AwaitEnd(t.Context(), patience))

	assert.True(t, f.list.IsRunning(f.parent))
	assert.True(t, f.list.IsRunning(stranger.parent))
	assert.True(t, f.list.IsRunning(stranger.child))
}

func TestFollow_AnotherOneCarriesTheProgramOn_SaysWhoItIsNow(
	t *testing.T,
) {
	f := startFamily(t)
	ticks := make(chan time.Time)
	handed := func(time.Duration) (<-chan time.Time, func()) { return ticks, func() {} }
	going := program.New(f.list, nobodys{}, handed, domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.parent, Group: f.parent.PID}, HasInterface: true})
	moved := make(chan domainRuntime.Process, 1)
	ended := make(chan bool)
	go func() {
		ended <- going.Follow(t.Context(), time.Second, func(process domainRuntime.Process) { moved <- process })
	}()
	ticks <- time.Time{}

	f.leave()
	ticks <- time.Time{}
	want := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.child, Group: f.parent.PID, First: f.parent}, HasInterface: true}
	assert.Equal(t, want, <-moved)

	require.NoError(t, f.open(f.child).Signal(t.Context(), domainstep.SignalKindKill))
	f.requireAllGone(t)
	close(ticks)
	assert.True(t, <-ended)
}

type asked struct {
	proclist.Proclist
	times map[domainRuntime.ProcessID]int
}

func (a asked) IsRunning(
	process domainRuntime.ProcessID,
) bool {
	a.times[process]++
	return a.Proclist.IsRunning(process)
}

func TestLook_AProcessThatLeadsNoGroup_IsNotedAndSignalledOnce(
	t *testing.T,
) {
	f := startFamily(t)
	list := asked{Proclist: f.list, times: map[domainRuntime.ProcessID]int{}}
	alone := program.New(list, nobodys{}, patiently, domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.child}})

	for range 100 {
		alone.Look()
	}
	assert.Equal(t, []domainRuntime.ProcessID{f.child}, alone.Present())

	clear(list.times)
	require.NoError(t, alone.Signal(t.Context(), domainstep.SignalKindGraceful))
	assert.Equal(t, map[domainRuntime.ProcessID]int{f.child: 1}, list.times)
	require.NoError(t, alone.AwaitEnd(t.Context(), patience))
}

func TestLook_NobodyKnownIsInTheGroup_IsNotedOnce(
	t *testing.T,
) {
	f, stranger := startFamily(t), startFamily(t)
	moved := program.New(f.list, nobodys{}, patiently, domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.child, Group: stranger.parent.PID}})

	for range 100 {
		moved.Look()
	}

	assert.Equal(t, []domainRuntime.ProcessID{f.child}, moved.Present())
}
