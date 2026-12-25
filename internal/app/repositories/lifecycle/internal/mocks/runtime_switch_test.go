package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockSwitchedRuntime_RemembersWhoInherited(
	t *testing.T,
) {
	const next = domain.Namespace("github.com/u/r@nightly")
	runtime := &mocks.MockSwitchedRuntime{}

	require.NoError(t, runtime.RenameOutput(t.Context(), "github.com/u/r@stable", next))
	require.NoError(t, runtime.Inherit(t.Context(), "github.com/u/r@stable", next))
	require.NoError(t, runtime.EndRuns(t.Context(), "a"))

	assert.Equal(t, []domain.Namespace{next}, runtime.Inherited)
}
