package readfault_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	eventstore "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/readfault"
)

func TestOf_TellsWhatStaysFromWhatPasses(
	t *testing.T,
) {
	tests := map[string]struct {
		cause error
		stays bool
	}{
		"nobody can decode it":       {assert.AnError, true},
		"its part of the file broke": {errors.New("eventstore: the file is damaged"), true},
		"the file is locked":         {eventstore.ErrRead, false},
		"nobody waits any more":      {context.Canceled, false},
		"it took too long":           {context.DeadlineExceeded, false},
		"the asker left":             {asynxModels.ErrContextCancelled, false},
		"core stops":                 {asynxModels.ErrShuttingDown, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			err := readfault.Of("github.com/user/repo@v1", fmt.Errorf("get: %w", tc.cause))

			require.ErrorIs(t, err, tc.cause)
			require.ErrorContains(t, err, "github.com/user/repo@v1")
			_, _, detail := apperrors.Describe(err)
			assert.Equal(t, tc.stays, detail != nil)
			assert.Equal(t, tc.stays, errorIsUnreadable(err))
		})
	}
}

func errorIsUnreadable(
	err error,
) bool {
	code, _, _ := apperrors.Describe(err)
	return code == apperrors.CodeStateUnreadable
}
