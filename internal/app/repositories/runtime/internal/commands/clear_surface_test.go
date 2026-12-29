package commands_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestClearSurface_RemovesSurfaceAndKeepsRest(
	t *testing.T,
) {
	ax, ns := runningWithSurface(t)
	_, err := ax.Send(context.Background(), runtimecmds.ClearSurface{Namespace: ns, ExecutionID: "e1"})
	require.NoError(t, err)

	got, err := ax.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, got.State)
	assert.Equal(t, 42, got.Execution.PID)
	assert.Nil(t, got.Execution.Surface)
}

func TestClearSurface_DoesNotMutatePrevious(
	t *testing.T,
) {
	cur := &domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{ID: "e1", Surface: &domainRuntime.Surface{Path: "/"}}}
	next := runtimecmds.ClearSurface{ExecutionID: "e1"}.EmitEvent(cur)
	assert.NotNil(t, cur.Execution.Surface)
	assert.Nil(t, next.Execution.Surface)
}

func TestClearSurface_RejectsSupersededExecution(
	t *testing.T,
) {
	ax, ns := runningWithSurface(t)
	_, err := ax.Send(context.Background(), runtimecmds.ClearSurface{Namespace: ns, ExecutionID: "other"})
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrExecutionSuperseded)

	got, err := ax.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.NotNil(t, got.Execution.Surface)
}

func TestClearSurface_NamesItsEvent(
	t *testing.T,
) {
	ns := testNs()
	cmd := runtimecmds.ClearSurface{Namespace: ns}
	assert.Equal(t, "runtime.surface_cleared."+ns.String(), cmd.EventName())
	assert.Equal(t, ns.String(), cmd.AggregateID())
}

func TestClearSurface_WithARunBeside_CarriesItAndTheProcess(
	t *testing.T,
) {
	row := surfaceRowWithARunBeside()
	withSurface := *row.Execution
	withSurface.Surface = &domainRuntime.Surface{Mode: "bridge"}
	before := row
	before.Execution = &withSurface

	got := runtimecmds.ClearSurface{Namespace: row.Ref, ExecutionID: "main"}.EmitEvent(&before)

	assert.Equal(t, row, got)
}
