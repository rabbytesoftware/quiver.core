package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestForgetSwitch(
	t *testing.T,
) {
	row := stableArrow()
	c := commands.ForgetSwitch{Namespace: row.Namespace}

	next := c.EmitEvent(&row)

	want := stableArrow()
	want.SwitchedFrom = ""
	assert.Equal(t, want, next)
	assert.Equal(t, domain.Namespace("github.com/u/r@beta"), row.SwitchedFrom)
	assert.Equal(t, "github.com/u/r@stable", c.AggregateID())
	assert.Equal(t, "arrow.switch_forgotten.github.com/u/r@stable", c.EventName())
	assert.True(t, c.ShouldSnapshot())
	assert.NoError(t, c.Validate(&row))
	assert.ErrorIs(t, c.Validate(nil), asynxModels.ErrValidation)
}
