package exposure_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/exposure"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const game = domain.Namespace("github.com/acme/game@stable")

type exposed struct {
	owner string
	names []string
}

func settled(
	t *testing.T,
	ports *mocks.Netbridge,
	rt *domainRuntime.ArrowRuntime,
	readErr error,
) (told []exposed) {
	t.Helper()
	ports.OnExpose = func(owner string, names []string) { told = append(told, exposed{owner: owner, names: names}) }
	e := exposure.New(ports, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) { return rt, readErr })
	e.Follow(t.Context(), game)
	require.NoError(t, e.Stop(t.Context()))
	return told
}

func TestFollow(
	t *testing.T,
) {
	running := &domainRuntime.ArrowRuntime{
		State:     domain.ArrowStateRunning,
		Execution: &domainRuntime.Execution{Ports: []string{"GAME_PORT"}},
	}
	testCases := []struct {
		name    string
		ports   *mocks.Netbridge
		runtime *domainRuntime.ArrowRuntime
		readErr error
		want    []exposed
	}{
		{name: "a run that goes on", ports: &mocks.Netbridge{}, runtime: running, want: []exposed{{owner: game.String(), names: []string{"GAME_PORT"}}}},
		{name: "no run", ports: &mocks.Netbridge{}, runtime: &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, want: []exposed{{owner: game.String()}}},
		{name: "a program that survived Core", ports: &mocks.Netbridge{}, runtime: &domainRuntime.ArrowRuntime{State: domain.ArrowStateDetached}},
		{name: "an arrow that was reset", ports: &mocks.Netbridge{}},
		{name: "a state that can't be read", ports: &mocks.Netbridge{}, readErr: errors.New("disk")},
		{name: "ports that can't be told", ports: &mocks.Netbridge{ExposeErr: errors.New("disk")}, runtime: running, want: []exposed{{owner: game.String(), names: []string{"GAME_PORT"}}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, settled(t, tc.ports, tc.runtime, tc.readErr))
		})
	}
}

type silentRouter struct {
	mocks.Netbridge
	asked chan struct{}
	ended error
}

func (s *silentRouter) Expose(
	ctx context.Context,
	_ string,
	_ []string,
) error {
	close(s.asked)
	<-ctx.Done()
	s.ended = ctx.Err()
	return s.ended
}

func TestStop_EndsWhatARouterKeepsWaiting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		silent := &silentRouter{asked: make(chan struct{})}
		e := exposure.New(silent, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{}, nil
		})
		e.Follow(t.Context(), game)
		<-silent.asked
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		began := time.Now()

		require.ErrorIs(t, e.Stop(ctx), context.DeadlineExceeded)

		assert.Equal(t, 30*time.Second, time.Since(began), "half of the time is left")
		assert.Equal(t, context.Canceled, silent.ended, "nothing goes on after Stop")
		assert.Empty(t, silent.Calls())
	})
}

func TestStop_BeginsNothingThatStillWaitedForItsTurn(
	t *testing.T,
) {
	silent := &silentRouter{asked: make(chan struct{})}
	e := exposure.New(silent, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{}, nil
	})
	e.Follow(t.Context(), game)
	<-silent.asked
	e.Follow(t.Context(), "github.com/acme/other@stable")
	e.Recover(t.Context(), []domain.Namespace{game, "github.com/acme/other@stable"})
	over, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, e.Stop(over), context.Canceled)
	require.NoError(t, e.Stop(t.Context()))

	assert.Empty(t, silent.Calls())
}

type renewingPorts struct {
	mocks.Netbridge
	renewing chan context.Context
}

func (r *renewingPorts) StartRenewal(
	ctx context.Context,
) {
	r.renewing <- ctx
}

func TestRecover_OutlivesWhoeverAskedForIt(
	t *testing.T,
) {
	var told []string
	ports := &renewingPorts{renewing: make(chan context.Context, 1)}
	ports.OnExpose = func(owner string, _ []string) { told = append(told, owner) }
	e := exposure.New(ports, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{}, nil
	})
	over, cancel := context.WithCancel(t.Context())
	cancel()

	e.Recover(over, []domain.Namespace{game})
	renewing := <-ports.renewing
	require.NoError(t, e.Stop(t.Context()))

	require.NoError(t, renewing.Err(), "the renewal ends with StopRenewal, not with the work that started it")
	assert.Equal(t, []string{game.String()}, told)
}

func TestStopRenewal_SaysWhenItHasNotEnded(
	t *testing.T,
) {
	ports := &mocks.Netbridge{StopRenewalErr: context.DeadlineExceeded}
	e := exposure.New(ports, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) { return nil, nil })

	require.ErrorIs(t, e.StopRenewal(t.Context()), context.DeadlineExceeded)
	e.Recover(t.Context(), nil)

	require.NoError(t, e.Stop(t.Context()))
	assert.Equal(t, []string{"stop renewal"}, ports.Calls())
}

func TestFollow_AfterStopTellsNothing(
	t *testing.T,
) {
	ports := &mocks.Netbridge{OnExpose: func(string, []string) { t.Error("told after Stop") }}
	e := exposure.New(ports, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{}, nil
	})
	require.NoError(t, e.Stop(t.Context()))

	e.Follow(t.Context(), game)
	e.Recover(t.Context(), []domain.Namespace{game})

	require.NoError(t, e.Stop(t.Context()))
	assert.Empty(t, ports.Calls())
}
