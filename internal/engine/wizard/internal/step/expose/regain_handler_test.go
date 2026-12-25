package expose

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step/naming"
)

func TestRegainHandler_TakesTheNamesOfItsFolderBack(
	t *testing.T,
) {
	regained, from := &names{}, []string{"/ns/github.com/acme/app@stable"}

	require.ErrorIs(t, NewRegainHandler(regained).Execute(t.Context(), request(), naming.Regain{From: from}), assert.AnError)

	assert.Equal(t, &names{workdir: request().WorkDir, from: from}, regained)
}
