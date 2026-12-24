package side_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestEnd_NothingBeside_IsRefused(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	row.SideRun = nil

	require.ErrorIs(t, side.End{ExecutionID: "side"}.Validate(&row), apperrors.ErrExecutionSuperseded)
	require.ErrorIs(t, side.End{ExecutionID: "side"}.Validate(nil), apperrors.ErrExecutionSuperseded)
}
