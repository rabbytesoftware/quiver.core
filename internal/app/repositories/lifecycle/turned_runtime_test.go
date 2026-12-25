package lifecycle

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func beginning(
	begun *[]string,
	verb string,
) func(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return func(
		context.Context,
		domainRuntime.RunOrder,
	) error {
		*begun = append(*begun, verb)
		return nil
	}
}

func TestTurnedRuntime_ABeginDuringTheTurnThatEndsItsJob_NeverStarts(
	t *testing.T,
) {
	for _, verb := range []string{"install", "update"} {
		t.Run(verb, beginningDuringTheTurn(verb))
	}
}

func beginningDuringTheTurn(
	verb string,
) func(t *testing.T) {
	return func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) { checkBeginDuringTheTurn(t, verb) })
	}
}

func checkBeginDuringTheTurn(
	t *testing.T,
	verb string,
) {
	begun := []string{}
	turned := newTurnedRuntime(&mocks.MockRuntime{
		BeginInstallFn: beginning(&begun, "install"), BeginUpdateFn: beginning(&begun, "update"),
	})
	begin := map[string]func(ctx context.Context, order domainRuntime.RunOrder) error{
		"install": turned.BeginInstall, "update": turned.BeginUpdate,
	}[verb]
	carrying, abandon := context.WithCancelCause(t.Context())
	answered := make(chan error, 1)

	require.NoError(t, turned.inTurn(t.Context(), "a", func() error {
		go func() { answered <- begin(carrying, domainRuntime.RunOrder{JobID: "a"}) }()
		synctest.Wait()
		assert.Empty(t, begun, "no run can begin between the look and the end")
		assert.NoError(t, begin(t.Context(), domainRuntime.RunOrder{JobID: "b"}), "another job goes on")
		abandon(apperrors.ErrInterrupted)
		return nil
	}))

	require.ErrorIs(t, <-answered, apperrors.ErrInterrupted)
	assert.Equal(t, []string{verb}, begun)
}

func TestTurnedRuntime_WhoeverGivesUp_WaitsNoLonger(
	t *testing.T,
) {
	synctest.Test(t, checkGivingUp)
}

func checkGivingUp(
	t *testing.T,
) {
	turned := newTurnedRuntime(&mocks.MockRuntime{})
	left, leave := context.WithCancel(t.Context())
	answered := make(chan error, 1)
	waitForTheTurn := func() {
		answered <- turned.inTurn(left, "a", func() error { return assert.AnError })
	}

	require.NoError(t, turned.inTurn(t.Context(), "a", func() error {
		go waitForTheTurn()
		synctest.Wait()
		leave()
		assert.ErrorIs(t, <-answered, context.Canceled)
		return nil
	}))
}

func TestTurnedRuntime_ARunThatHasBegun_IsNotCutOffWithItsCaller(
	t *testing.T,
) {
	caller, leave := context.WithCancel(t.Context())
	refused := func(
		ctx context.Context,
		_ domainRuntime.RunOrder,
	) error {
		leave()
		return ctx.Err()
	}
	turned := newTurnedRuntime(&mocks.MockRuntime{BeginInstallFn: refused, BeginUpdateFn: refused})

	require.NoError(t, turned.BeginInstall(caller, domainRuntime.RunOrder{JobID: "a"}))
	require.ErrorIs(t, turned.BeginUpdate(caller, domainRuntime.RunOrder{JobID: "a"}), context.Canceled)
	assert.NoError(t, turned.BeginUpdate(t.Context(), domainRuntime.RunOrder{JobID: "a"}))
}
