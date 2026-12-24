package manifestrefresh_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/manifestrefresh"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestSwitches_AnswerOnceTheyAreSet(
	t *testing.T,
) {
	switches := manifestrefresh.NewSwitches()

	_, isSwitching, err := switches.Refresh(t.Context(), "h/u/r@stable")
	assert.False(t, isSwitching)
	assert.NoError(t, err)

	switches.Set(func(
		_ context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, bool, error) {
		return &domain.Arrow{Namespace: ns}, true, assert.AnError
	})
	version, isSwitching, err := switches.Refresh(t.Context(), "h/u/r@stable")
	assert.Equal(t, &domain.Arrow{Namespace: "h/u/r@stable"}, version)
	assert.True(t, isSwitching)
	assert.ErrorIs(t, err, assert.AnError)
}
