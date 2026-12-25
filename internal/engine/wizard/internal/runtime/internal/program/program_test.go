package program_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

var everyKind = []domainstep.SignalKind{
	domainstep.SignalKindGraceful,
	domainstep.SignalKindInterrupt,
	domainstep.SignalKindKill,
}

func TestSignal_EveryKind_ReachesTheChildToo(
	t *testing.T,
) {
	for _, kind := range everyKind {
		t.Run(string(kind), func(
			t *testing.T,
		) {
			f := startFamily(t)

			require.NoError(t, f.open(f.parent).Signal(t.Context(), kind))

			f.requireAllGone(t)
		})
	}
}

func TestSignal_NumberBelongsToAnotherProgram_NothingIsSignalled(
	t *testing.T,
) {
	f := startFamily(t)
	earlier := f.parent
	earlier.Birth = "an earlier program with this number"
	stranger := program.New(f.list, nobodys{}, patiently, domainRuntime.Process{Family: domainRuntime.Family{ProcessID: earlier, Group: f.parent.PID}})

	for _, kind := range everyKind {
		require.ErrorIs(t, stranger.Signal(t.Context(), kind), program.ErrNotRunning)
	}

	require.NoError(t, stranger.AwaitEnd(t.Context(), patience))
	assert.Nil(t, left(stranger))
	assert.True(t, f.list.IsRunning(f.parent))
	assert.True(t, f.list.IsRunning(f.child))
}

func TestSignal_NumberAlone_IsNobody(
	t *testing.T,
) {
	f := startFamily(t)
	numberAlone := f.open(domainRuntime.ProcessID{PID: f.parent.PID})

	require.ErrorIs(t, numberAlone.Signal(t.Context(), domainstep.SignalKindKill), program.ErrNotRunning)
	assert.True(t, f.list.IsRunning(f.parent))
	assert.ErrorIs(t, f.open(domainRuntime.ProcessID{}).Signal(t.Context(), domainstep.SignalKindKill), program.ErrNotRunning)
}

func TestSignal_UnknownKind_IsRefused(
	t *testing.T,
) {
	f := startFamily(t)

	require.ErrorIs(t, f.open(f.parent).Signal(t.Context(), "bogus"), program.ErrInvalidSignal)

	assert.True(t, f.list.IsRunning(f.parent))
}

func TestAwaitEnd_ProgramGoesOn_SaysSo(
	t *testing.T,
) {
	f := startFamily(t)
	going := f.openImpatient(f.parent)

	err := going.AwaitEnd(t.Context(), patience)

	require.ErrorIs(t, err, program.ErrStillRunning)
	require.ErrorContains(t, err, "after 1m0s")
	assert.Equal(t, f.parent, left(going).ProcessID)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assert.ErrorIs(t, f.open(f.parent).AwaitEnd(ctx, patience), context.Canceled)
}

type everNew struct {
	proclist.Proclist
	last *int
}

func (e everNew) Family(
	domainRuntime.Process,
	[]domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	*e.last++
	return []domainRuntime.ProcessID{{PID: 1<<30 + *e.last, Birth: "never"}}, nil
}

func TestSignal_AnotherOneStartsEachTime_EndsWithItsTime(
	t *testing.T,
) {
	over, stop := context.WithDeadline(t.Context(), time.Time{})
	defer stop()
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	for ctx, want := range map[context.Context]error{over: program.ErrStillRunning, cancelled: context.Canceled} {
		rounds := 0
		going := program.New(everNew{Proclist: proclist.New(), last: &rounds}, nobodys{}, patiently, domainRuntime.Process{})

		require.ErrorIs(t, going.Signal(ctx, domainstep.SignalKindGraceful), want)
		assert.Equal(t, 2, rounds, "whoever was there is asked once")
	}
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
	assert.True(t, rest.Linger(t.Context(), patience/2, patience, tellNobody))
	assert.Equal(t, f.child, left(whole).ProcessID)
	require.NoError(t, whole.Signal(t.Context(), everyKind[2]))
	f.requireAllGone(t)
}

func TestLinger_OneGoesOnPastThePatience_SaysSo(
	t *testing.T,
) {
	f := startFamily(t)

	assert.False(t, f.openImpatient(f.parent).Linger(t.Context(), patience/2, patience, tellNobody))
}

func TestFollow_ABrowserIsOpened_IsTold(
	t *testing.T,
) {
	f := startFamily(t)
	running := program.New(f.list, standIn{process: f.child}, patiently, f.started())
	told := make(chan domainRuntime.Process, 1)
	ended := make(chan bool, 1)

	go func() {
		ended <- running.Follow(t.Context(), time.Second, func(
			process domainRuntime.Process,
		) {
			told <- process
		})
	}()

	now := <-told
	assert.Equal(t, f.parent, now.ProcessID)
	assert.Equal(t, []domainRuntime.ProcessID{f.child}, now.Spared)
	f.leave()
	assert.True(t, <-ended)
}

func TestSignal_OpenedAnewFromTheOneThatIsLeft_ReachesItsSiblingsToo(
	t *testing.T,
) {
	for _, kind := range everyKind {
		t.Run(string(kind), func(
			t *testing.T,
		) {
			f := startSiblings(t)
			going := program.New(f.list, nobodys{}, patiently, f.started())
			require.NotNil(t, left(going))
			f.leave()
			others := left(going)
			require.NotNil(t, others)
			assert.Equal(t, f.parent, others.First)

			again := program.New(f.list, nobodys{}, patiently, *others)
			again.Look()
			assert.Len(t, again.Rest(), 2)
			require.NoError(t, again.Signal(t.Context(), kind))

			require.NoError(t, again.AwaitEnd(t.Context(), patience))
			assert.False(t, slices.ContainsFunc(f.siblings, f.list.IsRunning))
		})
	}
}

type joinedBy struct {
	proclist.Proclist
	late domainRuntime.ProcessID
}

func (j *joinedBy) Family(
	process domainRuntime.Process,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	family, err := j.Proclist.Family(process, known)
	if !j.IsRunning(j.late) {
		return family, err
	}
	return append(family, j.late), err
}

func TestSignal_OneAppearsAfterIt_GetsOnlyTheKillAgain(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		kind     domainstep.SignalKind
		isKilled bool
	}{
		{name: "asked to quit", kind: domainstep.SignalKindGraceful, isKilled: false},
		{name: "killed", kind: domainstep.SignalKindKill, isKilled: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			f := startFamily(t)
			list := &joinedBy{Proclist: f.list}
			going := program.New(list, nobodys{}, impatiently, f.started())
			require.NoError(t, going.Signal(t.Context(), tc.kind))
			f.requireAllGone(t)
			late, leave := startAlone(t)
			list.late = late

			going.Linger(t.Context(), time.Second, patience, tellNobody)

			assert.Equal(t, tc.isKilled, leave() != nil)
		})
	}
}

func TestNew_ItsOwnFolderWasSavedThroughALink_IsKnownByTheRealOne(
	t *testing.T,
) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(folder, link); err != nil {
		t.Skipf("this system makes no links: %v", err)
	}
	itself, err := proclist.New().Identify(os.Getpid())
	require.NoError(t, err)

	found := left(program.New(proclist.New(), nobodys{}, patiently, domainRuntime.Process{
		Family: domainRuntime.Family{ProcessID: itself, Own: []string{link}},
	}))

	require.NotNil(t, found)
	assert.Equal(t, []string{folder}, found.Own)
}
