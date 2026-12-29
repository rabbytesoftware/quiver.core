package filelock_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	first, err := filelock.Hold(t.Context(), path, time.Hour)
	require.NoError(t, err)

	second, err := filelock.Hold(over(), path, time.Hour)

	require.ErrorIs(t, err, filelock.ErrHeld)
	assert.Nil(t, second)
	require.NoError(t, first.Close())
}

func TestHold_SecondOwner_IsRefusedWhenItsPatienceIsOver(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "core.lock")
	first, err := filelock.TryHold(path)
	require.NoError(t, err)

	second, err := filelock.Hold(t.Context(), path, 0)

	require.ErrorIs(t, err, filelock.ErrHeld)
	assert.Nil(t, second)
	require.NoError(t, first.Close())
}

func TestHold_SecondOwner_GetsItOnceItIsFree(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "core.lock")
	first, err := filelock.Hold(t.Context(), path, time.Hour)
	require.NoError(t, err)
	got := make(chan error, 1)
	go func() {
		second, err := filelock.Hold(t.Context(), path, time.Hour)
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
	held, err := filelock.Hold(t.Context(), filepath.Join(t.TempDir(), "missing", "core.lock"), time.Hour)

	require.ErrorContains(t, err, "filelock: ")
	assert.Nil(t, held)
}

func TestHolder_IsWhoeverHoldsItLast(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "core.lock")
	require.NoError(t, os.WriteFile(path, []byte("99999999999"), 0o600))
	held, err := filelock.TryHold(path)
	require.NoError(t, err)

	holder, err := filelock.Holder(path)

	require.NoError(t, err)
	assert.Equal(t, os.Getpid(), holder)
	require.NoError(t, held.Close())
}

func TestHolder_NobodyIsNamed_Fails(
	t *testing.T,
) {
	empty := filepath.Join(t.TempDir(), "core.lock")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))
	for name, path := range map[string]string{
		"no number": empty,
		"no file":   empty + ".missing",
	} {
		t.Run(name, func(
			t *testing.T,
		) {
			holder, err := filelock.Holder(path)

			require.ErrorContains(t, err, "filelock: ")
			assert.Zero(t, holder)
		})
	}
}
