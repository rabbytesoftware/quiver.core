package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestMethodRunning_NamesTheMethodInTheAnswer(
	t *testing.T,
) {
	err := fmt.Errorf("begin update: %w", apperrors.NewMethodRunning("backup"))

	code, sentence, detail := apperrors.Describe(err)

	require.ErrorIs(t, err, apperrors.ErrMethodRunning)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
	assert.Equal(t, "method_running", code)
	assert.Equal(t, "another method is already running beside the arrow", sentence)
	assert.Equal(t, map[string]any{"method": "backup"}, detail)
}
