package commands

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRequireAlone_AMethodRunsBeside_IsRefused(
	t *testing.T,
) {
	require.NoError(t, requireAlone("update", &domainRuntime.ArrowRuntime{}))

	err := requireAlone("update", &domainRuntime.ArrowRuntime{SideRun: &domainRuntime.Execution{Method: "backup"}})

	require.ErrorIs(t, err, asynxModels.ErrValidation)
	assert.ErrorIs(t, err, apperrors.ErrMethodRunning)
}

func TestRequireRun_AndRequireCurrent(
	t *testing.T,
) {
	run := &domainRuntime.Execution{ID: "run"}
	running := &domainRuntime.ArrowRuntime{Ref: "github.com/u/r@v1", Execution: run}
	stopping := &domainRuntime.ArrowRuntime{Ref: "github.com/u/r@v1", Execution: &domainRuntime.Execution{ID: "stop", Stops: run}}
	tests := map[string]struct {
		row     *domainRuntime.ArrowRuntime
		run     error
		current error
	}{
		"it runs":         {running, nil, nil},
		"it is stopped":   {stopping, nil, apperrors.ErrExecutionSuperseded},
		"nothing runs":    {&domainRuntime.ArrowRuntime{Ref: "github.com/u/r@v1"}, apperrors.ErrExecutionSuperseded, apperrors.ErrExecutionSuperseded},
		"there is no row": {nil, asynxModels.ErrValidation, asynxModels.ErrValidation},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.ErrorIs(t, requireRun("op", tc.row, "run"), tc.run)
			assert.ErrorIs(t, requireCurrentExecution("op", tc.row, "run"), tc.current)
		})
	}
}
