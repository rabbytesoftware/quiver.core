package repositories_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type measuredCatalog struct {
	ucmocks.MockArrow
	asked   chan domain.Namespace
	history []string
}

func (c *measuredCatalog) RecordUsage(
	ctx context.Context,
	ns domain.Namespace,
) error {
	c.asked <- ns
	<-ctx.Done()
	c.history = append(c.history, "the usage ended")
	return ctx.Err()
}

func (c *measuredCatalog) Shutdown(
	context.Context,
) error {
	c.history = append(c.history, "the arrow store closed")
	return nil
}

func TestWireUsage_ARunThatEndedWellIsMeasuredUntilTheStoreCloses(
	t *testing.T,
) {
	var order []string
	var ended func(
		context.Context,
		domainRuntime.ArrowRuntime,
	)
	cat := &measuredCatalog{asked: make(chan domain.Namespace)}
	c := shutdownRecorder(&order, nil)
	c.Arrow = cat
	c.Runtime = &ucmocks.MockRuntime{OnRuntimeEndedFn: func(fn func(
		context.Context,
		domainRuntime.ArrowRuntime,
	),
	) error {
		ended = fn
		return nil
	}}
	require.NoError(t, c.WireUsage())

	ended(context.Background(), domainRuntime.ArrowRuntime{Ref: "github.com/u/r@stable", LastReturn: &domainRuntime.Return{
		Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess,
	}})
	asked := <-cat.asked
	err := c.Shutdown(context.Background())

	require.NoError(t, err)
	assert.Equal(t, domain.Namespace("github.com/u/r@stable"), asked)
	assert.Equal(t, []string{"the usage ended", "the arrow store closed"}, cat.history)
}

func TestWireUsage_PropagatesRegistrationErrors(
	t *testing.T,
) {
	boom := errors.New("register failed")
	c := &repositories.Container{
		Arrow: &ucmocks.MockArrow{},
		Runtime: &ucmocks.MockRuntime{OnRuntimeEndedFn: func(func(
			context.Context,
			domainRuntime.ArrowRuntime,
		),
		) error {
			return boom
		}},
	}

	require.ErrorIs(t, c.WireUsage(), boom)
}
