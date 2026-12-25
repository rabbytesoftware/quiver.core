package errors_test

import (
	"fmt"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestOutputLostError_SaysWhy(
	t *testing.T,
) {
	err := fmt.Errorf("read output: %w", apperrors.NewOutputLost(syscall.ENOSPC))

	require.ErrorIs(t, err, apperrors.ErrOutputNotFound)
	assert.Equal(t, description{
		code:     "output_not_found",
		sentence: "the output of the last run could not be kept: " + syscall.ENOSPC.Error(),
	}, describe(err))
}
