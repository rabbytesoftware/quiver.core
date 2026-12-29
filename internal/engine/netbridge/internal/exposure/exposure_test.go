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

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/exposure"
)

const (
	game  = "github.com/acme/game@stable"
	other = "github.com/acme/other@stable"
)

type opened struct {
	owner string
	names []string
}

func recording(
	told *[]opened,
	err error,
) exposure.OpenFn {
	return func(
		_ context.Context,
		owner string,
		names []string,
	) error {
		*told = append(*told, opened{owner: owner, names: names})
		return err
	}
}

func TestExpose_OpensInTheBackgroundWhatIsNamed(
	t *testing.T,
) {
	for name, failed := range map[string]error{"it can": nil, "it can't, which fails nobody": errors.New("disk")} {
		t.Run(name, func(t *testing.T) {
			var told []opened
			e := exposure.New(recording(&told, failed))

			e.Expose(t.Context(), game, []string{"GAME_PORT"})

			require.NoError(t, e.Stop(t.Context()))
			assert.Equal(t, []opened{{owner: game, names: []string{"GAME_PORT"}}}, told)
		})
	}
}

func TestExpose_TheSameAgain_AsksNothing(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		var told []opened
		e := exposure.New(recording(&told, nil))
		for _, names := range [][]string{nil, nil, {"GAME_PORT"}, {"GAME_PORT"}} {
			e.Expose(t.Context(), game, names)
			synctest.Wait()
		}
		e.Forget(game)
		e.Expose(t.Context(), game, []string{"GAME_PORT"})

		require.NoError(t, e.Stop(t.Context()))
		assert.Equal(t, []opened{{owner: game}, {owner: game, names: []string{"GAME_PORT"}}, {owner: game, names: []string{"GAME_PORT"}}}, told)
	})
}

func TestExpose_TheLastOneWins(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		var told []opened
		letGo := make(chan struct{})
		e := exposure.New(func(
			ctx context.Context,
			owner string,
			names []string,
		) error {
			<-letGo
			return recording(&told, nil)(ctx, owner, names)
		})
		e.Expose(t.Context(), game, []string{"GAME_PORT"})
		synctest.Wait()
		e.Expose(t.Context(), game, []string{"ADMIN_PORT"})
		e.Expose(t.Context(), game, nil)

		close(letGo)

		require.NoError(t, e.Stop(t.Context()))
		assert.Equal(t, []opened{{owner: game, names: []string{"GAME_PORT"}}, {owner: game}, {owner: game}}, told)
	})
}

type silentRouter struct {
	asked chan struct{}
	ended error
}

func (s *silentRouter) open(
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
		e := exposure.New(silent.open)
		e.Expose(t.Context(), game, nil)
		<-silent.asked
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		began := time.Now()

		require.ErrorIs(t, e.Stop(ctx), context.DeadlineExceeded)

		assert.Equal(t, 30*time.Second, time.Since(began), "half of the time is left")
		assert.Equal(t, context.Canceled, silent.ended, "nothing goes on after Stop")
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
		err = exposure.New(silent.open).Settle(ctx, game, nil)
		waited = time.Since(began)
	})
	return waited, err
}

func TestSettle_AsksAgainForTheSame_AndAPortNeverFailsARun(
	t *testing.T,
) {
	var told []opened
	e := exposure.New(recording(&told, errors.New("disk")))

	require.NoError(t, e.Settle(t.Context(), game, nil))
	require.NoError(t, e.Settle(t.Context(), game, nil))

	assert.Equal(t, []opened{{owner: game}, {owner: game}}, told)
}

func TestExpose_OneOwnerDoesNotWaitForAnother(
	t *testing.T,
) {
	answered := make(chan struct{})
	told := make(chan string, 1)
	e := exposure.New(func(
		_ context.Context,
		owner string,
		_ []string,
	) error {
		if owner == game {
			<-answered
			return nil
		}
		told <- owner
		return nil
	})

	e.Expose(t.Context(), game, nil)
	e.Expose(t.Context(), other, nil)

	assert.Equal(t, other, <-told)
	close(answered)
	require.NoError(t, e.Stop(t.Context()))
}

type stubbornRouter struct {
	asked int
	letGo chan struct{}
}

func (s *stubbornRouter) open(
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
		e := exposure.New(stubborn.open)
		e.Expose(t.Context(), game, nil)
		synctest.Wait()
		e.Expose(t.Context(), game, []string{"GAME_PORT"})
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
		e := exposure.New(stubborn.open)
		e.Expose(t.Context(), game, nil)
		synctest.Wait()

		require.NoError(t, e.Settle(t.Context(), game, nil))

		assert.Equal(t, 1, strings.Count(logged.String(), "netbridge: ports not settled"), logged.String())
		close(stubborn.letGo)
		require.NoError(t, e.Stop(t.Context()))
	})
}

func TestExpose_AfterStop_AsksNothing(
	t *testing.T,
) {
	var told []opened
	e := exposure.New(recording(&told, nil))
	require.NoError(t, e.Stop(t.Context()))

	e.Expose(t.Context(), game, nil)

	require.NoError(t, e.Stop(t.Context()))
	assert.Empty(t, told)
}
