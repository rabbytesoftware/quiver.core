package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestProgramLeftError_NamesTheArrowAndTheProgram(
	t *testing.T,
) {
	err := fmt.Errorf("begin install: %w", apperrors.NewProgramLeft("a/library@v1", 5000))

	require.ErrorIs(t, err, apperrors.ErrProgramLeft)
	assert.EqualError(t, err, "begin install: a program that the last run of a/library@v1 left still runs and can't be ended: process 5000")
}
