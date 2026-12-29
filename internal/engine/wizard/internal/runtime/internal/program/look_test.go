package program_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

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

func TestLook_OneThatIsApart_IsDescribedOnce(
	t *testing.T,
) {
	f := startFamily(t)
	list := described{Proclist: f.list, times: map[domainRuntime.ProcessID]int{}}
	running := program.New(list, patiently, f.started()).Without(func(
		entry proclist.Entry,
	) bool {
		return entry.ProcessID == f.child
	})

	for range 100 {
		running.Look()
	}

	assert.Equal(t, 1, list.times[f.child])
	assert.LessOrEqual(t, list.times[f.parent], 60)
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

	found := left(program.New(&readWhileItHandedOver{Proclist: f.list}, patiently, f.started()))

	require.NotNil(t, found)
	assert.Equal(t, f.parent, found.ProcessID)
}

func TestNoteFirstOver_TheListStillShowsIt_TheProgramIsTheOther(
	t *testing.T,
) {
	f := startFamily(t)
	want := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.child, Group: f.parent.PID, First: f.parent}}
	running := program.New(f.list, patiently, f.started())

	running.NoteFirstOver()

	for _, going := range []program.Program{running, running.Without(nil)} {
		assert.Equal(t, want, left(going))
		assert.Equal(t, []domainRuntime.ProcessID{f.child}, going.Present())
	}
}
