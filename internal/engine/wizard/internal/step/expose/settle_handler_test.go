package expose

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step/naming"
)

func TestSettleHandler_SettlesTheNamesOfItsFolder(
	t *testing.T,
) {
	settled := &names{}

	require.ErrorIs(t, NewSettleHandler(settled).Execute(t.Context(), request(), naming.Settle{}), assert.AnError)

	assert.Equal(t, &names{settled: request().WorkDir}, settled)
}
