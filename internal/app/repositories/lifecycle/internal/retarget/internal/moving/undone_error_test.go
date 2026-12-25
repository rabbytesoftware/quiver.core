package moving

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestUndoneError_IsNoReasonToGiveUp(
	t *testing.T,
) {
	err := &undoneError{reason: apperrors.ErrAlreadyExists, cause: errors.New("in use")}

	assert.EqualError(t, err, apperrors.ErrAlreadyExists.Error()+", and a move could not be undone: in use")
	assert.NotErrorIs(t, err, apperrors.ErrAlreadyExists)
}
