package lifecycle

import (
	"context"
	"testing"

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
	begun := []string{}
	turned := &turnedRuntime{Runtime: &mocks.MockRuntime{
		BeginInstallFn: beginning(&begun, "install"), BeginUpdateFn: beginning(&begun, "update"),
	}}
	verbs := map[string]func(ctx context.Context, order domainRuntime.RunOrder) error{
		"install": turned.BeginInstall, "update": turned.BeginUpdate,
	}
	for verb, begin := range verbs {
		require.NoError(t, begin(t.Context(), domainRuntime.RunOrder{}))
		require.ErrorIs(t, beginDuringTheTurn(t, turned, begin), apperrors.ErrInterrupted, verb)
	}
	assert.ElementsMatch(t, []string{"install", "update"}, begun)
}

func beginDuringTheTurn(
	t *testing.T,
	turned *turnedRuntime,
	begin func(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error,
) error {
	t.Helper()
	carrying, abandon := context.WithCancelCause(t.Context())
	comes, answered := make(chan struct{}), make(chan error, 1)
	comeIn := func() {
		close(comes)
		answered <- begin(carrying, domainRuntime.RunOrder{})
	}
	require.NoError(t, turned.whileNothingBegins(func() error {
		go comeIn()
		<-comes
		assert.False(t, turned.turn.TryRLock(), "no run can begin between the look and the end")
		abandon(apperrors.ErrInterrupted)
		return nil
	}))
	return <-answered
}
