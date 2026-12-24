package row_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRequireAlone_AMethodRunsBeside_NamesIt(
	t *testing.T,
) {
	require.NoError(t, row.RequireAlone("update", &domainRuntime.ArrowRuntime{}))

	err := row.RequireAlone("update", &domainRuntime.ArrowRuntime{SideRun: &domainRuntime.Execution{Method: "backup"}})

	require.ErrorIs(t, err, asynxModels.ErrValidation)
	code, _, detail := apperrors.Describe(err)
	assert.Equal(t, "method_running", code)
	assert.Equal(t, "backup", detail["method"])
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
		"there is no row": {nil, apperrors.ErrExecutionSuperseded, apperrors.ErrExecutionSuperseded},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.ErrorIs(t, row.RequireRun("op", tc.row, "run"), tc.run)
			assert.ErrorIs(t, row.RequireCurrent("op", tc.row, "run"), tc.current)
		})
	}
}
