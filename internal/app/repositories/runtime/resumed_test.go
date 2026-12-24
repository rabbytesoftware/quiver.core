package runtime_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestResumeRecovery_HasNothingLeftWhenEveryRowIsSettled(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)
	require.NoError(t, h.repo.ResumeRecovery(t.Context()))

	h.repo.Start(t.Context(), nothingEnded, nothingTakenAway)

	require.NoError(t, h.repo.ResumeRecovery(t.Context()))
}

func TestTakeNeeds_NothingIsLeft_IsRefused(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateReady, nil)

	require.ErrorIs(t, h.repo.TakeNeeds(t.Context(), gameServer), asynxModels.ErrValidation)
}
