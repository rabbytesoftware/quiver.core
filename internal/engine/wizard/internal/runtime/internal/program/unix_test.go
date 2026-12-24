//go:build darwin || linux

package program_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

func TestAwaitEnd_FirstProcessIsGone_TheRestIsStillTheProgram(
	t *testing.T,
) {
	f := startFamily(t)
	going := f.open(f.parent)
	require.ErrorIs(t, going.AwaitEnd(t.Context(), time.Millisecond), program.ErrStillRunning)

	f.leave()

	require.ErrorIs(t, going.AwaitEnd(t.Context(), time.Millisecond), program.ErrStillRunning)
	assert.Equal(t, &domainRuntime.Process{ProcessID: f.child, Group: f.parent.PID}, going.Left())

	again := program.New(f.list, everyTick, *going.Left())
	require.NoError(t, again.Signal(domainstep.SignalKindGraceful))
	require.NoError(t, again.AwaitEnd(t.Context(), time.Minute))
	f.requireAllGone(t)
}

func TestSignal_ProcessThatLeadsNoGroup_ReachesOnlyThatProcess(
	t *testing.T,
) {
	f := startFamily(t)

	require.NoError(t, f.open(f.child).Signal(domainstep.SignalKindGraceful))
	require.NoError(t, f.open(f.child).AwaitEnd(t.Context(), time.Minute))

	assert.True(t, f.list.IsRunning(f.parent))
}

func TestSignal_IsNotInTheGroupItWasRecordedWith_ReachesOnlyThatProcess(
	t *testing.T,
) {
	f, stranger := startFamily(t), startFamily(t)
	moved := program.New(f.list, everyTick, domainRuntime.Process{ProcessID: f.child, Group: stranger.parent.PID})

	require.NoError(t, moved.Signal(domainstep.SignalKindKill))
	require.NoError(t, moved.AwaitEnd(t.Context(), time.Minute))

	assert.True(t, f.list.IsRunning(f.parent))
	assert.True(t, f.list.IsRunning(stranger.parent))
	assert.True(t, f.list.IsRunning(stranger.child))
}
