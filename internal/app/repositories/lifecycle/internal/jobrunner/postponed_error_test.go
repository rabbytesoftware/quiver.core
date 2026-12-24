package jobrunner

import (
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestPostponedError_IsNoRefusal(
	t *testing.T,
) {
	err := &postponedError{cause: apperrors.ErrStateViolation}

	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.ErrorContains(t, err, "not done yet: ")
	assert.True(t, isRefusal(apperrors.ErrStateViolation))
	assert.False(t, isRefusal(err))
}
