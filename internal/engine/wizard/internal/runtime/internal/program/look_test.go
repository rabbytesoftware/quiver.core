package program_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

func TestLook_OnceSpared_StaysSoWhateverThePersonChoosesNext(
	t *testing.T,
) {
	f := startFamily(t)
	theirs := &standIn{process: f.child}
	running := program.New(f.list, theirs, patiently, f.started())
	assert.Equal(t, []domainRuntime.ProcessID{f.child}, left(running).Spared)

	theirs.process = domainRuntime.ProcessID{}
	fromItsRow := program.New(f.list, nobodys{}, patiently, *left(running))

	for _, going := range []program.Program{running, fromItsRow} {
		assert.Equal(t, []domainRuntime.ProcessID{f.child}, left(going).Spared)
	}
	require.NoError(t, fromItsRow.Signal(t.Context(), domainstep.SignalKindKill))
	require.NoError(t, fromItsRow.AwaitEnd(t.Context(), patience))
	assert.False(t, f.list.IsRunning(f.parent))
	assert.True(t, f.list.IsRunning(f.child))
}

func TestLook_CountedForAMinute_CountsWhateverThePersonChoosesNext(
	t *testing.T,
) {
	f := startFamily(t)
	theirs := &standIn{}
	running := program.New(f.list, theirs, patiently, f.started())
	for range 60 {
		running.Look()
	}

	theirs.process = f.child

	assert.Empty(t, left(running).Spared)
	assert.Len(t, running.Rest(), 2)
}

type described struct {
	proclist.Proclist
	times map[domainRuntime.ProcessID]int
}

func (d described) Describe(
	processes []domainRuntime.ProcessID,
) []proclist.Entry {
	for _, process := range processes {
		d.times[process]++
	}
	return d.Proclist.Describe(processes)
}

func TestLook_OneThatIsSpared_IsDescribedOnce(
	t *testing.T,
) {
	f := startFamily(t)
	list := described{Proclist: f.list, times: map[domainRuntime.ProcessID]int{}}
	running := program.New(list, &standIn{process: f.child}, patiently, f.started())

	for range 100 {
		running.Look()
	}

	assert.Equal(t, 1, list.times[f.child])
	assert.LessOrEqual(t, list.times[f.parent], 60)
}

func TestLeft_TheBrowserIsTheArrowItself_AllCount(
	t *testing.T,
) {
	f := startFamily(t)
	itself := program.New(f.list, standIn{process: f.parent}, patiently, f.started())

	require.NotNil(t, left(itself))
	assert.True(t, left(itself).IsBrowser)
	assert.Len(t, itself.Rest(), 2)
}

type readWhileItHandedOver struct {
	proclist.Proclist
	reads int
}

func (r *readWhileItHandedOver) Family(
	process domainRuntime.Process,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	r.reads++
	if r.reads == 1 {
		return nil, nil
	}
	return r.Proclist.Family(process, known)
}

func TestLook_ItHandsOverWhileItIsRead_IsNotOver(
	t *testing.T,
) {
	f := startFamily(t)

	found := left(program.New(&readWhileItHandedOver{Proclist: f.list}, nobodys{}, patiently, f.started()))

	require.NotNil(t, found)
	assert.Equal(t, f.parent, found.ProcessID)
}

func TestNoteFirstOver_TheListStillShowsIt_TheProgramIsTheOther(
	t *testing.T,
) {
	f := startFamily(t)
	want := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.child, Group: f.parent.PID, First: f.parent}}
	running := program.New(f.list, nobodys{}, patiently, f.started())

	running.NoteFirstOver()

	for _, going := range []program.Program{running, running.Without(nil)} {
		assert.Equal(t, want, left(going))
		assert.Equal(t, []domainRuntime.ProcessID{f.child}, going.Present())
	}
}
