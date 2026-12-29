package stopping

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

func TestTarget_ProgramHasEndedBefore_IsDone(
	t *testing.T,
) {
	stopped := &target{program: &fakeProgram{}}

	require.NoError(t, stopped.Signal(t.Context(), domainstep.SignalKindGraceful, time.Second))
	assert.NoError(t, stopped.settle(t.Context()))
}

func TestTarget_CannotBeSignalled_SaysSo(
	t *testing.T,
) {
	refused := errors.New("refused")
	stopped := &target{program: &fakeProgram{isRunning: true, signalErr: refused}}

	assert.ErrorIs(t, stopped.Signal(t.Context(), domainstep.SignalKindGraceful, time.Second), refused)
}

func TestTarget_AnotherStepEndsIt_ForgetsTheTimeThatWasOver(
	t *testing.T,
) {
	running := &fakeProgram{isRunning: true, awaitErr: runtime.ErrStillRunning, endsOn: domainstep.SignalKindKill}
	stopped := &target{program: running}

	require.ErrorIs(t, stopped.Signal(t.Context(), domainstep.SignalKindGraceful, time.Second), runtime.ErrStillRunning)
	require.ErrorIs(t, stopped.settle(t.Context()), runtime.ErrStillRunning)
	require.NoError(t, stopped.Signal(t.Context(), domainstep.SignalKindKill, time.Second))

	assert.NoError(t, stopped.settle(t.Context()))
	assert.Equal(t, []time.Duration{time.Second, time.Second}, running.patiences)
}
