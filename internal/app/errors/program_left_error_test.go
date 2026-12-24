package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestProgramLeftError_IsSaidEvenWhenADependencyFailedForIt(
	t *testing.T,
) {
	left := apperrors.NewProgramLeft("a/library@v1", 5000)
	needed := apperrors.NewAffectedArrows(apperrors.ErrDependencyFailed, []domain.Namespace{"a/library@v1"})
	for name, err := range map[string]error{"itself": left, "in a job": fmt.Errorf("%w: %w", needed, left)} {
		t.Run(name, func(
			t *testing.T,
		) {
			code, sentence, detail := apperrors.Describe(err)

			require.ErrorIs(t, err, apperrors.ErrProgramLeft)
			assert.Equal(t, "program_left", code)
			assert.Equal(t, "a program that the last run of a/library@v1 left still runs and can't be ended: process 5000", sentence)
			assert.Equal(t, map[string]any{"namespace": "a/library@v1", "pid": 5000}, detail)
		})
	}
}
