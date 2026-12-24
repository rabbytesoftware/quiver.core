package reach_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/reach"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type program struct {
	runtime.Program
	kinds   []domainstep.SignalKind
	isBound bool
	err     error
}

func (p *program) Signal(
	ctx context.Context,
	kind domainstep.SignalKind,
) error {
	_, p.isBound = ctx.Deadline()
	p.kinds = append(p.kinds, kind)
	return p.err
}

func TestSignal_OnlySignals(
	t *testing.T,
) {
	running := &program{}
	require.NoError(t, reach.New(running).Signal(t.Context(), domainstep.SignalKindInterrupt, time.Minute))
	assert.Equal(t, []domainstep.SignalKind{domainstep.SignalKindInterrupt}, running.kinds)
	assert.True(t, running.isBound)

	gone := &program{err: runtime.ErrNotRunning}
	assert.ErrorIs(t, reach.New(gone).Signal(t.Context(), domainstep.SignalKindKill, time.Minute), runtime.ErrNotRunning)
}
