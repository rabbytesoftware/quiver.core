package internal

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_SecondCoreInTheSameFolder_WaitsForTheFirstOne(
	t *testing.T,
) {
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	folder := t.TempDir()
	first, err := New(t.Context(), "v0.0.0-test", "test-build", WithHomeDir(folder))
	require.NoError(t, err)
	over, cancel := context.WithCancel(t.Context())
	cancel()

	_, refused := New(over, "v0.0.0-test", "test-build", WithHomeDir(folder))
	require.NoError(t, first.Shutdown())
	second, err := New(t.Context(), "v0.0.0-test", "test-build", WithHomeDir(folder))

	require.NoError(t, err)
	require.NoError(t, second.Shutdown())
	require.ErrorIs(t, refused, ErrHomeInUse)
	assert.ErrorContains(t, refused, folder)
}
