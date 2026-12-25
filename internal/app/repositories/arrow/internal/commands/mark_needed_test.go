package commands_test

import (
	"testing"
	"time"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMarkNeeded(
	t *testing.T,
) {
	command := commands.MarkNeeded{Namespace: testNs()}

	require.NoError(t, command.Validate(&domain.Arrow{}))
	require.ErrorIs(t, command.Validate(nil), asynxModels.ErrValidation)
	assert.Equal(t, domain.Arrow{Namespace: testNs()}, command.EmitEvent(&domain.Arrow{Namespace: testNs(), Dropped: true, Brought: true}))
	assert.Equal(t, testNs().String(), command.AggregateID())
	assert.Equal(t, "arrow.needed."+testNs().String(), command.EventName())
	assert.True(t, command.ShouldSnapshot())
}

func TestDropped_EndsWithTheInstallation(
	t *testing.T,
) {
	dropped := domain.Arrow{Namespace: testNs(), InstalledAt: time.Unix(1, 0), Dropped: true, Brought: true}

	assert.Equal(t, domain.Arrow{Namespace: testNs()}, commands.MarkUninstalled{Namespace: testNs()}.EmitEvent(&dropped))
}

func TestDropped_EndsWhenAPersonAsksForTheArrow(
	t *testing.T,
) {
	wanted := commands.SetUserInstalled{Namespace: testNs()}.EmitEvent(&domain.Arrow{Dropped: true, Brought: true})

	assert.Equal(t, domain.Arrow{UserInstalled: true}, wanted)
}
