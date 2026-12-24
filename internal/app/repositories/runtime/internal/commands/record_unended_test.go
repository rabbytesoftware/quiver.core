package commands

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRecordUnended_ChangesNothingElse(
	t *testing.T,
) {
	living := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 43, Birth: "1"}}}
	cmd := RecordUnended{Namespace: "a/app@v1", Unended: domainRuntime.Processes{living}}
	row := domainRuntime.ArrowRuntime{Ref: "a/app@v1", State: domain.ArrowStateReady}
	want := row
	want.Unended = domainRuntime.Processes{living}

	require.ErrorIs(t, cmd.Validate(nil), asynxModels.ErrValidation)
	require.ErrorIs(t, cmd.Validate(&domainRuntime.ArrowRuntime{}), asynxModels.ErrValidation)
	require.NoError(t, cmd.Validate(&row))
	assert.Equal(t, want, cmd.EmitEvent(&row))
	assert.Equal(t, "runtime.unended_recorded.a/app@v1", cmd.EventName())
	assert.Equal(t, "a/app@v1", cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}
