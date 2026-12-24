package exposure_test

import (
	"context"
	"errors"
	"testing"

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
	e.Follow(game)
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

func TestFollow_DoesNotWaitForTheRouter(
	t *testing.T,
) {
	asked, answer := make(chan struct{}), make(chan struct{})
	ports := &mocks.Netbridge{OnExpose: func(string, []string) {
		close(asked)
		<-answer
	}}
	e := exposure.New(ports, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{}, nil
	})

	e.Follow(game)
	<-asked
	expired, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, e.Stop(expired), context.Canceled)
	close(answer)
	require.NoError(t, e.Stop(t.Context()))
}

func TestFollow_AfterStopTellsNothing(
	t *testing.T,
) {
	ports := &mocks.Netbridge{OnExpose: func(string, []string) { t.Error("told after Stop") }}
	e := exposure.New(ports, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{}, nil
	})
	require.NoError(t, e.Stop(t.Context()))

	e.Follow(game)
	e.Recover([]domain.Namespace{game})

	require.NoError(t, e.Stop(t.Context()))
	assert.Empty(t, ports.Calls())
}
