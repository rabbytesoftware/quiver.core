package program_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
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

			require.NoError(t, f.open(f.parent).Signal(kind))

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
	left := program.New(f.list, nobodys{}, patiently, domainRuntime.Process{ProcessID: earlier, Family: domainRuntime.Family{Group: f.parent.PID}})

	for _, kind := range everyKind {
		require.ErrorIs(t, left.Signal(kind), program.ErrNotRunning)
	}

	require.NoError(t, left.AwaitEnd(t.Context(), patience))
	assert.Nil(t, left.Left())
	assert.True(t, f.list.IsRunning(f.parent))
	assert.True(t, f.list.IsRunning(f.child))
}

func TestSignal_NumberAlone_IsNobody(
	t *testing.T,
) {
	f := startFamily(t)
	numberAlone := f.open(domainRuntime.ProcessID{PID: f.parent.PID})

	require.ErrorIs(t, numberAlone.Signal(domainstep.SignalKindKill), program.ErrNotRunning)
	assert.True(t, f.list.IsRunning(f.parent))
	assert.ErrorIs(t, f.open(domainRuntime.ProcessID{}).Signal(domainstep.SignalKindKill), program.ErrNotRunning)
}

func TestSignal_UnknownKind_IsRefused(
	t *testing.T,
) {
	f := startFamily(t)

	require.ErrorIs(t, f.open(f.parent).Signal("bogus"), program.ErrInvalidSignal)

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
	assert.Equal(t, f.parent, going.Left().ProcessID)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assert.ErrorIs(t, f.open(f.parent).AwaitEnd(ctx, patience), context.Canceled)
}
