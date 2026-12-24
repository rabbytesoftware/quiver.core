package filelock_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
)

func over() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestHold_SecondOwner_IsRefusedWhenItsTimeIsOver(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "core.lock")
	first, err := filelock.Hold(t.Context(), path)
	require.NoError(t, err)

	second, err := filelock.Hold(over(), path)

	require.ErrorIs(t, err, filelock.ErrHeld)
	assert.Nil(t, second)
	require.NoError(t, first.Close())
}

func TestHold_SecondOwner_GetsItOnceItIsFree(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "core.lock")
	first, err := filelock.Hold(t.Context(), path)
	require.NoError(t, err)
	got := make(chan error, 1)
	go func() {
		second, err := filelock.Hold(t.Context(), path)
		if err == nil {
			err = second.Close()
		}
		got <- err
	}()

	require.NoError(t, first.Close())

	assert.NoError(t, <-got)
}

func TestHold_NoFolder_Fails(
	t *testing.T,
) {
	held, err := filelock.Hold(t.Context(), filepath.Join(t.TempDir(), "missing", "core.lock"))

	require.ErrorContains(t, err, "filelock: ")
	assert.Nil(t, held)
}
