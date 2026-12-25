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

func TestLend_OnlyUsingItIsFree(
	t *testing.T,
) {
	names := hold.New()
	letGo, err := names.Take(t.Context(), stable, nightly)
	require.NoError(t, err)
	_, err = names.Use("stop", stable)
	require.ErrorIs(t, err, apperrors.ErrStateViolation)

	names.Lend(stable, nightly)

	leave, err := names.Use("stop", stable)
	require.NoError(t, err)
	leave()
	assert.False(t, names.IsTaken(stable))
	_, err = names.Enter("add", other, stable)
	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	_, err = names.Take(t.Context(), stable)
	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	for _, enter := range []func(string, ...domain.Namespace) (func(), error){names.Enter, names.Need} {
		_, err = enter("add", nightly)
		require.EqualError(t, err, "cannot add: arrow is waiting for its app to be closed, to switch to another version")
	}
	_, err = names.Use("stop", nightly)
	require.EqualError(t, err, "cannot stop: arrow is waiting for its app to be closed, to switch to another version")
	assert.True(t, names.IsTaken(nightly))

	letGo()

	leave, err = names.Enter("add", other, stable)
	require.NoError(t, err)
	leave()
}

func TestLend_ANameNobodyTook_StaysFree(
	t *testing.T,
) {
	names := hold.New()

	names.Lend(stable, nightly)

	leave, err := names.Enter("add", stable)
	require.NoError(t, err)
	leave()
}

func TestReclaim_WaitsForWhoUsesIt(
	t *testing.T,
) {
	names := hold.New()
	_, err := names.Take(t.Context(), stable, nightly)
	require.NoError(t, err)
	names.Lend(stable, nightly)
	leave, err := names.Use("stop", stable)
	require.NoError(t, err)
	over, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, names.Reclaim(over, stable, nightly), context.Canceled)
	assert.False(t, names.IsTaken(stable), "it is lent as before")

	reclaimed := make(chan error, 1)
	go func() { reclaimed <- names.Reclaim(t.Context(), stable, nightly) }()
	leave()
	require.NoError(t, <-reclaimed)
	assert.True(t, names.IsTaken(stable))
	_, err = names.Enter("add", nightly)
	require.EqualError(t, err, "cannot add: arrow is switching to another version")
}

func TestEnter_SeveralNames_AreInsideTogether(
	t *testing.T,
) {
	names := hold.New()
	leave, err := names.Enter("update", stable, other, stable)
	require.NoError(t, err)
	over, cancel := context.WithCancel(t.Context())
	cancel()
	for _, ns := range []domain.Namespace{stable, other} {
		_, err := names.Take(over, ns)
		require.ErrorIs(t, err, context.Canceled)
	}

	leave()

	_, err = names.Take(over, stable, other)
	assert.NoError(t, err)
}

func TestTake_ANameWrittenInCapitals_IsTheSame(
	t *testing.T,
) {
	names := hold.New()
	_, err := names.Take(t.Context(), stable)
	require.NoError(t, err)

	_, err = names.Enter("reset", "github.com/user/app@STABLE")

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.True(t, names.IsTaken("github.com/user/app@STABLE"))
}

type noticed struct {
	context.Context

	asked chan struct{}
}

func (n *noticed) Done() <-chan struct{} {
	select {
	case n.asked <- struct{}{}:
	default:
	}
	return n.Context.Done()
}

func TestTake_WhoIsInside_CanStillGoFurther(
	t *testing.T,
) {
	names := hold.New()
	leave, err := names.Enter("update", stable)
	require.NoError(t, err)
	waits := &noticed{Context: t.Context(), asked: make(chan struct{}, 1)}
	taken := make(chan error, 1)
	go func() {
		_, err := names.Take(waits, stable)
		taken <- err
	}()
	<-waits.asked

	further, err := names.Need("put back", stable)
	require.NoError(t, err, "a switch that waits shuts nobody out who is inside")
	further()
	assert.False(t, names.IsTaken(stable))
	_, err = names.Take(t.Context(), stable)
	require.ErrorIs(t, err, apperrors.ErrStateViolation, "another switch comes too late")
	_, err = names.Enter("reset", stable)
	require.ErrorIs(t, err, apperrors.ErrStateViolation, "a request for the name itself too")
	leave()

	require.NoError(t, <-taken)
	_, err = names.Need("update", stable)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}
