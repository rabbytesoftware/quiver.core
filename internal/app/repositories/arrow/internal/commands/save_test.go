package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestSaveArrow_WritesTheRowAsItIs(
	t *testing.T,
) {
	row := domain.Arrow{Namespace: "github.com/user/app@nightly", Readme: "mine", UserInstalled: true}
	command := commands.SaveArrow{Row: row}

	require.NoError(t, command.Validate(nil))
	require.NoError(t, command.Validate(&domain.Arrow{Readme: "other"}))

	assert.Equal(t, "github.com/user/app@nightly", command.AggregateID())
	assert.Equal(t, "arrow.added.github.com/user/app@nightly", command.EventName())
	assert.True(t, command.ShouldSnapshot())
	assert.Equal(t, row, command.EmitEvent(&domain.Arrow{Readme: "other"}))
}

func TestSaveArrow_ARowWithoutASelector_IsRefused(
	t *testing.T,
) {
	command := commands.SaveArrow{Row: domain.Arrow{Namespace: "github.com/user/app"}}

	assert.ErrorIs(t, command.Validate(nil), asynxModels.ErrValidation)
}
