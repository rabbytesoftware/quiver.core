package program_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type nobodys struct{}

func (nobodys) IsNamedIn(
	string,
	[]string,
) bool {
	return false
}

func (nobodys) Is(
	proclist.Entry,
	[]string,
) bool {
	return false
}

func (nobodys) Among(
	[]proclist.Entry,
	domainRuntime.Process,
) []domainRuntime.ProcessID {
	return nil
}

type standIn struct {
	nobodys
	process domainRuntime.ProcessID
}

func (s standIn) Is(
	entry proclist.Entry,
	_ []string,
) bool {
	return entry.ProcessID == s.process
}

func (s standIn) Among(
	entries []proclist.Entry,
	process domainRuntime.Process,
) []domainRuntime.ProcessID {
	if process.IsBrowser {
		return nil
	}
	var found []domainRuntime.ProcessID
	for _, entry := range entries {
		if entry.ProcessID == s.process {
			found = append(found, entry.ProcessID)
		}
	}
	return found
}

func (f family) started() domainRuntime.Process {
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: f.parent, Group: f.parent.PID}}
}

func TestSignal_TheChildIsThePersonsBrowser_OnlyTheOthersEnd(
	t *testing.T,
) {
	for _, kind := range everyKind {
		t.Run(string(kind), func(
			t *testing.T,
		) {
			f := startFamily(t)
			spared := program.New(f.list, standIn{process: f.child}, patiently, f.started())

			require.NoError(t, spared.Signal(t.Context(), kind))

			require.NoError(t, spared.AwaitEnd(t.Context(), patience))
			assert.Nil(t, left(spared))
			assert.False(t, f.list.IsRunning(f.parent))
			assert.True(t, f.list.IsRunning(f.child))
		})
	}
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

func TestWithout_WhatIsApart_DoesNotCountButIsSignalledWithTheWhole(
	t *testing.T,
) {
	f := startFamily(t)
	whole := f.open(f.parent)
	require.NotNil(t, left(whole))
	self, err := os.Executable()
	require.NoError(t, err)
	rest := whole.Without(func(
		entry proclist.Entry,
	) bool {
		return entry.ProcessID == f.child
	})

	rest.Look()
	entries := rest.Rest()
	require.Len(t, entries, 1)
	assert.ElementsMatch(t, []domainRuntime.ProcessID{f.parent, f.child}, rest.Present())
	assert.Equal(t, f.parent, entries[0].ProcessID)
	assert.Equal(t, filepath.Base(self), filepath.Base(entries[0].Path))

	f.leave()
	assert.True(t, rest.Linger(t.Context(), patience/2, patience, func(domainRuntime.Process) {}))
	assert.Equal(t, f.child, left(whole).ProcessID)
	require.NoError(t, whole.Signal(t.Context(), everyKind[2]))
	f.requireAllGone(t)
}

func TestLinger_OneGoesOnPastThePatience_SaysSo(
	t *testing.T,
) {
	f := startFamily(t)

	assert.False(t, f.openImpatient(f.parent).Linger(t.Context(), patience/2, patience, func(domainRuntime.Process) {}))
}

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

func TestFollow_ABrowserIsOpened_IsTold(
	t *testing.T,
) {
	f := startFamily(t)
	running := program.New(f.list, standIn{process: f.child}, patiently, f.started())
	told := make(chan domainRuntime.Process, 1)
	ended := make(chan bool, 1)

	go func() {
		ended <- running.Follow(t.Context(), time.Second, func(process domainRuntime.Process) { told <- process })
	}()

	now := <-told
	assert.Equal(t, f.parent, now.ProcessID)
	assert.Equal(t, []domainRuntime.ProcessID{f.child}, now.Spared)
	f.leave()
	assert.True(t, <-ended)
}
