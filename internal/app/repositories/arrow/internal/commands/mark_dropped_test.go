package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMarkDropped(
	t *testing.T,
) {
	command := commands.MarkDropped{Namespace: testNs()}
	testCases := []struct {
		name string
		row  domain.Arrow
		want domain.Arrow
	}{
		{"a dependency", domain.Arrow{Namespace: testNs()}, domain.Arrow{Namespace: testNs(), Dropped: true}},
		{"what a person asked for", domain.Arrow{UserInstalled: true}, domain.Arrow{UserInstalled: true}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, command.Validate(&tc.row))
			assert.Equal(t, tc.want, command.EmitEvent(&tc.row))
		})
	}
	require.ErrorIs(t, command.Validate(nil), asynxModels.ErrValidation)
	assert.Equal(t, testNs().String(), command.AggregateID())
	assert.Equal(t, "arrow.dropped."+testNs().String(), command.EventName())
	assert.True(t, command.ShouldSnapshot())
}
