package exposure_test

import (
	"bytes"
	"context"
	"errors"
	"log"
	"log/slog"
	"strings"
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

const (
	game  = domain.Namespace("github.com/acme/game@stable")
	other = domain.Namespace("github.com/acme/other@stable")
)

func noRun(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return &domainRuntime.ArrowRuntime{}, nil
}

type exposed struct {
	owner string
	names []string
}

func settled(
	t *testing.T,
	nb *mocks.Netbridge,
	rt *domainRuntime.ArrowRuntime,
	readErr error,
) (told []exposed) {
	t.Helper()
	nb.OnExpose = func(owner string, names []string) { told = append(told, exposed{owner: owner, names: names}) }
	e := exposure.New(nb, func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) { return rt, readErr })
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
		nb      *mocks.Netbridge
		runtime *domainRuntime.ArrowRuntime
		readErr error
		want    []exposed
	}{
		{name: "a run that goes on", nb: &mocks.Netbridge{}, runtime: running, want: []exposed{{owner: game.String(), names: []string{"GAME_PORT"}}}},
		{name: "a run with another beside it", nb: &mocks.Netbridge{}, runtime: &domainRuntime.ArrowRuntime{
			State:     domain.ArrowStateRunning,
			Execution: &domainRuntime.Execution{Ports: []string{"GAME_PORT", "SHARED_PORT"}},
			SideRun:   &domainRuntime.Execution{Ports: []string{"BACKUP_PORT", "SHARED_PORT"}},
		}, want: []exposed{{owner: game.String(), names: []string{"BACKUP_PORT", "GAME_PORT", "SHARED_PORT"}}}},
		{name: "a run that is being stopped", nb: &mocks.Netbridge{}, runtime: &domainRuntime.ArrowRuntime{
			State:     domain.ArrowStateStopping,
			Execution: &domainRuntime.Execution{Stops: running.Execution},
		}, want: []exposed{{owner: game.String(), names: []string{"GAME_PORT"}}}},
		{name: "no run", nb: &mocks.Netbridge{}, runtime: &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, want: []exposed{{owner: game.String()}}},
		{name: "a program that survived Core", nb: &mocks.Netbridge{}, runtime: &domainRuntime.ArrowRuntime{State: domain.ArrowStateDetached}, want: []exposed{{owner: game.String()}}},
		{name: "an arrow that was reset", nb: &mocks.Netbridge{}, want: []exposed{{owner: game.String()}}},
		{name: "a state that can't be read", nb: &mocks.Netbridge{}, readErr: errors.New("disk"), want: []exposed{{owner: game.String()}}},
		{name: "ports that can't be told", nb: &mocks.Netbridge{ExposeErr: errors.New("disk")}, runtime: running, want: []exposed{{owner: game.String(), names: []string{"GAME_PORT"}}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, settled(t, tc.nb, tc.runtime, tc.readErr))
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
	s.asked <- struct{}{}
	<-ctx.Done()
	s.ended = ctx.Err()
	return s.ended
}

func TestStop_EndsWhatARouterKeepsWaiting(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		silent := &silentRouter{asked: make(chan struct{}, 2)}
		e := exposure.New(silent, noRun)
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

func TestSettle_WaitsForTheRouterAsLongAsItMay(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		caller time.Duration
		want   error
		waited time.Duration
	}{
		{name: "the router stays silent", caller: time.Minute, waited: 30 * time.Second},
		{name: "the caller gives up", caller: 10 * time.Second, want: context.DeadlineExceeded, waited: 10 * time.Second},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			waited, err := settledBySilence(t, tc.caller)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.waited, waited)
		})
	}
}

func settledBySilence(
	t *testing.T,
	caller time.Duration,
) (waited time.Duration, err error) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		silent := &silentRouter{asked: make(chan struct{}, 1)}
		ctx, cancel := context.WithTimeout(t.Context(), caller)
		defer cancel()
		began := time.Now()
		err = exposure.New(silent, noRun).Settle(ctx, game)
		waited = time.Since(began)
	})
	return waited, err
}

func TestSettle_ClosesWhatNoRunNeeds(
	t *testing.T,
) {
	var told []exposed
	nb := &mocks.Netbridge{ExposeErr: errors.New("disk")}
	nb.OnExpose = func(owner string, names []string) { told = append(told, exposed{owner: owner, names: names}) }

	require.NoError(t, exposure.New(nb, noRun).Settle(t.Context(), game), "a port never fails a run")

	assert.Equal(t, []exposed{{owner: game.String()}}, told)
}

func TestFollow_OneArrowDoesNotWaitForAnother(
	t *testing.T,
) {
	answered := make(chan struct{})
	told := make(chan string, 1)
	nb := &mocks.Netbridge{OnExpose: func(owner string, _ []string) {
		if owner == game.String() {
			<-answered
			return
		}
		told <- owner
	}}
	e := exposure.New(nb, noRun)

	e.Follow(t.Context(), game)
	e.Follow(t.Context(), other)

	assert.Equal(t, other.String(), <-told)
	close(answered)
	require.NoError(t, e.Stop(t.Context()))
}

type stubbornRouter struct {
	mocks.Netbridge
	asked int
	letGo chan struct{}
}

func (s *stubbornRouter) Expose(
	context.Context,
	string,
	[]string,
) error {
	s.asked++
	<-s.letGo
	return nil
}

func TestStop_EndsWhatStillWaitedForItsTurn(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		stubborn := &stubbornRouter{letGo: make(chan struct{})}
		e := exposure.New(stubborn, noRun)
		e.Follow(t.Context(), game)
		synctest.Wait()
		e.Follow(t.Context(), game)
		synctest.Wait()
		over, cancel := context.WithCancel(t.Context())
		cancel()

		require.ErrorIs(t, e.Stop(over), context.Canceled)
		synctest.Wait()
		close(stubborn.letGo)
		require.NoError(t, e.Stop(t.Context()))

		assert.Equal(t, 1, stubborn.asked)
	})
}

func captureLog(
	t *testing.T,
) *bytes.Buffer {
	t.Helper()
	logged, earlier, writer, flags := &bytes.Buffer{}, slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	t.Cleanup(func() {
		slog.SetDefault(earlier)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	return logged
}

func TestSettle_SaysThatItsTurnDidNotCome(
	t *testing.T,
) {
	logged := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		stubborn := &stubbornRouter{letGo: make(chan struct{})}
		e := exposure.New(stubborn, noRun)
		e.Follow(t.Context(), game)
		synctest.Wait()

		require.NoError(t, e.Settle(t.Context(), game))

		assert.Equal(t, 1, strings.Count(logged.String(), "runtime: ports not settled"), logged.String())
		close(stubborn.letGo)
		require.NoError(t, e.Stop(t.Context()))
	})
}

type renewingPorts struct {
	mocks.Netbridge
	renewing context.Context
}

func (r *renewingPorts) StartRenewal(
	ctx context.Context,
) {
	r.renewing = ctx
}

func TestStartRenewal_OutlivesWhoeverAskedForIt(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		nb := &renewingPorts{}
		over, cancel := context.WithCancel(t.Context())
		e := exposure.New(nb, noRun)

		e.StartRenewal(over)
		cancel()
		synctest.Wait()
		require.NoError(t, e.Stop(t.Context()))

		require.NotNil(t, nb.renewing)
		assert.NoError(t, nb.renewing.Err(), "the renewal ends with StopRenewal")
	})
}

func TestStartRenewal_WaitsUntilWhatWasFollowedBeforeIsTold(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		answered := make(chan struct{})
		nb := &mocks.Netbridge{OnExpose: func(
			string,
			[]string,
		) {
			<-answered
		}}
		e := exposure.New(nb, noRun)
		e.Follow(t.Context(), game)

		e.StartRenewal(t.Context())
		synctest.Wait()
		assert.Empty(t, nb.Calls())

		close(answered)
		synctest.Wait()
		assert.Equal(t, []string{"start renewal"}, nb.Calls())
		require.NoError(t, e.Stop(t.Context()))
	})
}

func TestStartRenewal_CoreStopsMeanwhile_NeverStarts(
	t *testing.T,
) {
	silent := &silentRouter{asked: make(chan struct{}, 1)}
	e := exposure.New(silent, noRun)
	e.Follow(t.Context(), game)
	<-silent.asked
	e.StartRenewal(t.Context())
	over, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, e.Stop(over), context.Canceled)
	require.NoError(t, e.Stop(t.Context()))

	assert.Empty(t, silent.Calls())
}

func TestFollow_AfterTheRenewalStarted_IsStillTold(
	t *testing.T,
) {
	told := make(chan string, 1)
	nb := &mocks.Netbridge{OnExpose: func(
		owner string,
		_ []string,
	) {
		told <- owner
	}}
	synctest.Test(t, func(
		t *testing.T,
	) {
		e := exposure.New(nb, noRun)
		e.StartRenewal(t.Context())
		synctest.Wait()

		e.Follow(t.Context(), game)

		require.NoError(t, e.Stop(t.Context()))
	})
	assert.Equal(t, game.String(), <-told)
}

func TestStopRenewal_SaysWhenItHasNotEnded(
	t *testing.T,
) {
	nb := &mocks.Netbridge{StopRenewalErr: context.DeadlineExceeded}

	require.ErrorIs(t, exposure.New(nb, noRun).StopRenewal(t.Context()), context.DeadlineExceeded)

	assert.Equal(t, []string{"stop renewal"}, nb.Calls())
}

func TestFollow_AfterStopTellsNothing(
	t *testing.T,
) {
	nb := &mocks.Netbridge{OnExpose: func(string, []string) { t.Error("told after Stop") }}
	e := exposure.New(nb, noRun)
	require.NoError(t, e.Stop(t.Context()))

	e.Follow(t.Context(), game)

	require.NoError(t, e.Stop(t.Context()))
}
