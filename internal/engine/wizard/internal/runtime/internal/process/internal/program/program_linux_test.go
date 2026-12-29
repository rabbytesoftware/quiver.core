package program

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func TestTake_WhileTheSystemCannotBeRead_KeepsTheProgramUnsignalled(
	t *testing.T,
) {
	ctx := context.Background()
	leader, _, _ := startGroup(t)
	startedAt := startOf(t, leader)
	t.Setenv("HOST_PROC", t.TempDir())

	program, err := Take(ctx, leader, startedAt, killGroup)
	require.NoError(t, err)
	assert.False(t, program.HasEnded(ctx))
	err = program.Signal(ctx, domainstep.SignalKindKill)
	require.Error(t, err)
	assert.NotErrorIs(t, err, models.ErrProgramGone)

	_, err = StartedAt(ctx, leader)
	assert.Error(t, err)
}
