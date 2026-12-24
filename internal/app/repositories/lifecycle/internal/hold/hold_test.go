package hold_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	stable  = domain.Namespace("github.com/user/app@stable")
	nightly = domain.Namespace("github.com/user/app@nightly")
	other   = domain.Namespace("github.com/user/other@stable")
)

func TestTake_RefusesEveryRequestUntilItIsLetGo(
	t *testing.T,
) {
	names := hold.New()

	letGo, err := names.Take(t.Context(), stable, nightly)

	require.NoError(t, err)
	for _, ns := range []domain.Namespace{stable, nightly} {
		_, err := names.Enter("update", ns)
		require.EqualError(t, err, "cannot update: arrow is switching to another version")
		assert.True(t, names.IsTaken(ns))
	}
	leave, err := names.Enter("update", other)
	require.NoError(t, err)
	leave()

	letGo()
	letGo()

	assert.False(t, names.IsTaken(stable))
	leave, err = names.Enter("update", stable)
	require.NoError(t, err)
	leave()
}

func TestTake_OneThatIsTaken_TakesNeither(
	t *testing.T,
) {
	names := hold.New()
	letGo, err := names.Take(t.Context(), stable)
	require.NoError(t, err)
	defer letGo()

	_, err = names.Take(t.Context(), nightly, stable)

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.False(t, names.IsTaken(nightly))
}

func TestTake_WaitsForTheRequestsThatCameBefore(
	t *testing.T,
) {
	names := hold.New()
	first, err := names.Enter("update", stable)
	require.NoError(t, err)
	second, err := names.Enter("stop", stable)
	require.NoError(t, err)
	taken := make(chan error, 1)
	go func() {
		_, err := names.Take(t.Context(), stable)
		taken <- err
	}()

	first()
	first()
	assert.Empty(t, taken)
	second()

	require.NoError(t, <-taken)
	assert.True(t, names.IsTaken(stable))
}

func TestTake_NobodyWaitsAnyMore_LetsGo(
	t *testing.T,
) {
	names := hold.New()
	leave, err := names.Enter("update", stable)
	require.NoError(t, err)
	defer leave()
	over, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = names.Take(over, stable, nightly)

	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, names.IsTaken(stable))
	assert.False(t, names.IsTaken(nightly))
}
