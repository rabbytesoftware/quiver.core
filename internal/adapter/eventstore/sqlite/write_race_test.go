package sqlite_test

import (
	"errors"
	"fmt"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
)

func TestIsLostRace(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want bool
	}{
		{"nothing failed", nil, false},
		{"another write came first", fmt.Errorf("append: %w", eventstoreSqlite.ErrVersionConflict), true},
		{"the event was stored and not delivered", errors.Join(eventstoreSqlite.ErrVersionConflict, asynxModels.ErrDispatcherClosed), false},
		{"any other failure", asynxModels.ErrPipelineFailed, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, eventstoreSqlite.IsLostRace(tc.err))
		})
	}
}
