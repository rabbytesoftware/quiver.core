package program_test

import (
	"context"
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
