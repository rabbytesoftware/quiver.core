package store_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func TestCacheError_WorkDirOfAnotherIdentity_IsAConflict(
	t *testing.T,
) {
	err := store.CacheError(vault.ErrWorkDirCollision)

	require.ErrorIs(t, err, apperrors.ErrAlreadyExists)
	assert.ErrorIs(t, err, vault.ErrWorkDirCollision)
}

func TestCacheError_AnythingElse_KeepsTheCause(
	t *testing.T,
) {
	diskFull := errors.New("disk full")

	err := store.CacheError(diskFull)

	require.ErrorIs(t, err, diskFull)
	assert.NotErrorIs(t, err, apperrors.ErrAlreadyExists)
}
