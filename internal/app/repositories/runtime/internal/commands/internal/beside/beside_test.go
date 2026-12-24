package beside_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/beside"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRequireNothing_AMethodRunsBeside_NamesIt(
	t *testing.T,
) {
	require.NoError(t, beside.RequireNothing("update", &domainRuntime.ArrowRuntime{}))

	err := beside.RequireNothing("update", &domainRuntime.ArrowRuntime{SideRun: &domainRuntime.Execution{Method: "backup"}})

	require.ErrorIs(t, err, asynxModels.ErrValidation)
	code, _, detail := apperrors.Describe(err)
	assert.Equal(t, "method_running", code)
	assert.Equal(t, "backup", detail["method"])
}
