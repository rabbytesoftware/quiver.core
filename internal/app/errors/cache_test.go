package errors_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func TestFromCache_WorkDirOfAnotherIdentity_IsAConflict(
	t *testing.T,
) {
	err := apperrors.FromCache(vault.ErrWorkDirCollision)

	require.ErrorIs(t, err, apperrors.ErrAlreadyExists)
	assert.ErrorIs(t, err, vault.ErrWorkDirCollision)
}

func TestFromCache_AnythingElse_KeepsTheCause(
	t *testing.T,
) {
	diskFull := errors.New("disk full")

	err := apperrors.FromCache(diskFull)

	require.ErrorIs(t, err, diskFull)
	assert.NotErrorIs(t, err, apperrors.ErrAlreadyExists)
}
