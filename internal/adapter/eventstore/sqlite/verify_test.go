package sqlite

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func storedEvents(
	t *testing.T,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "events.db")
	store, err := NewEventStore(path)
	require.NoError(t, err)
	require.NoError(t, store.Atomically(t.Context(), func(tx asynxModels.Tx) error {
		return tx.Append(t.Context(), "events:a", 1, bytes.Repeat([]byte("x"), 32<<10))
	}))
	require.NoError(t, store.Close())
	return path
}

func overwrite(
	t *testing.T,
	path string,
	at int64,
	size int,
) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = file.WriteAt(bytes.Repeat([]byte{0xff}, size), at)
	require.NoError(t, err)
	require.NoError(t, file.Close())
}

func TestVerify_ADatabaseOrAnEmptyPlace_IsSound(
	t *testing.T,
) {
	require.NoError(t, Verify(storedEvents(t)))
	require.NoError(t, Verify(filepath.Join(t.TempDir(), "new.db")))
}

func TestVerify_ADamagedFile(
	t *testing.T,
) {
	testCases := []struct {
		name string
		at   int64
		size int
	}{
		{"its head is gone", 0, 100},
		{"a part in the middle is gone", 8192, 16384},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := storedEvents(t)
			overwrite(t, path, tc.at, tc.size)

			require.ErrorIs(t, Verify(path), ErrDamaged)
		})
	}
}

func TestVerify_AFileThatCannotBeOpened_IsNotCalledDamaged(
	t *testing.T,
) {
	err := Verify(t.TempDir())

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrDamaged)
}

type sqliteError int

func (e sqliteError) Error() string { return "sqlite" }

func (e sqliteError) Code() int { return int(e) }

func TestVerdictOf(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		err     error
		damaged bool
	}{
		{"corrupt", sqliteError(codeCorrupt), true},
		{"corrupt, with more detail", sqliteError(codeCorrupt | 1<<8), true},
		{"no database", sqliteError(codeNotDatabase), true},
		{"busy", sqliteError(5), false},
		{"not from sqlite", assert.AnError, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := verdictOf(tc.err)

			require.ErrorIs(t, got, tc.err)
			assert.Equal(t, tc.damaged, errors.Is(got, ErrDamaged))
		})
	}
}
