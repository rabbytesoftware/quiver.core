package deps

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type names = map[domain.Namespace][]domain.Namespace

var stopped = domainRuntime.Return{Method: domain.MethodStop, Outcome: domainRuntime.ExecutionOutcomeSuccess}

func TestRunWithServices_StartsEachAfterItsOwn(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		named names
		want  []string
	}{
		{name: "none", want: []string{"start shop"}},
		{name: "in the manifest's order", named: names{shop: {database, cache}}, want: []string{"service database", "service cache", "start shop"}},
		{name: "a service's own first", named: names{shop: {database}, database: {disk}}, want: []string{"service disk", "service database", "start shop"}},
		{name: "one that two of them need, once", named: names{shop: {database, cache}, database: {disk}, cache: {disk}}, want: []string{"service disk", "service database", "service cache", "start shop"}},
		{name: "named without a version", named: names{shop: {database.BareNamespace()}}, want: []string{"service database", "start shop"}},
		{name: "services that name each other", named: names{shop: {database}, database: {cache}, cache: {database, shop}}, want: []string{"service cache", "service database", "start shop"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newServicesWorld(tc.named)

			require.NoError(t, w.run(t, shop))

			assert.Equal(t, tc.want, w.happened())
		})
	}
}

func TestRunWithServices_OneThatRunsIsLeftAsItIs(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateRunning, domain.ArrowStateDetached} {
		t.Run(string(state), func(t *testing.T) {
			w := newServicesWorld(names{shop: {database}})
			w.set(database, state, &domainRuntime.Execution{Method: domain.MethodExecute})

			require.NoError(t, w.run(t, shop))
			w.end(shop, stopped)

			assert.Equal(t, []string{"start shop"}, w.happened())
		})
	}
}

func TestRunWithServices_StartedByThePersonAtTheSameMoment(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}})
	w.runtime.BeginServiceFn = func(ctx context.Context, ns domain.Namespace) error {
		return errors.Join(w.beginExecution(ctx, ns, domain.MethodExecute, nil), w.beginService(ctx, ns))
	}

	require.NoError(t, w.run(t, shop))
	w.end(shop, stopped)

	assert.Equal(t, []string{"start database", "start shop"}, w.happened())
}

func TestRunWithServices_RefusedStartStartsNothing(
	t *testing.T,
) {
	testCases := []struct {
		name string
		row  domainRuntime.ArrowRuntime
	}{
		{name: "absent", row: domainRuntime.ArrowRuntime{State: domain.ArrowStateAbsent}},
		{name: "running", row: domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning}},
		{name: "stopping", row: domainRuntime.ArrowRuntime{State: domain.ArrowStateStopping}},
		{name: "outdated", row: domainRuntime.ArrowRuntime{State: domain.ArrowStateOutdated, PendingDepSync: &domainRuntime.DepSyncInfo{}}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newServicesWorld(names{shop: {database}})
			w.rows[shop] = tc.row

			err := w.run(t, shop)

			assert.Equal(t, apperrors.NewStateViolation("run", tc.name), err)
			assert.Empty(t, w.happened())
		})
	}
}

func TestRunWithServices_NoRowIsRefused(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}})
	delete(w.rows, shop)

	err := w.run(t, shop)

	assert.Equal(t, apperrors.NewStateViolation("run", "absent"), err)
	assert.Empty(t, w.happened())
}

func TestRunWithServices_NewVersionAvailableStillStarts(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}})
	w.set(shop, domain.ArrowStateOutdated, nil)

	require.NoError(t, w.run(t, shop))

	assert.Equal(t, []string{"service database", "start shop"}, w.happened())
}

func TestRunWithServices_StartRightAfterStop(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		state domain.ArrowState
		run   *domainRuntime.Execution
	}{
		{name: "still stopping", state: domain.ArrowStateStopping, run: &domainRuntime.Execution{Method: domain.MethodStop}},
		{name: "still draining", state: domain.ArrowStateDraining},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			startsOnceTheServiceEnded(t, domainRuntime.ArrowRuntime{State: tc.state, Execution: tc.run})
		})
	}
}

func startsOnceTheServiceEnded(
	t *testing.T,
	busy domainRuntime.ArrowRuntime,
) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		w := newServicesWorld(names{shop: {database}})
		w.set(database, busy.State, busy.Execution)
		answered := make(chan error, 1)
		go func() { answered <- w.run(t, shop) }()
		synctest.Wait()
		require.Empty(t, w.happened())

		w.end(database, stopped)

		require.NoError(t, <-answered)
		assert.Equal(t, []string{"service database", "start shop"}, w.happened())
		assert.Equal(t, []domain.ArrowState{domain.ArrowStateRunning, domain.ArrowStateRunning}, w.states(database, shop))
	})
}

func TestRunWithServices_TheServiceIsForgottenWhileItStops(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		w := newServicesWorld(names{shop: {database}})
		w.set(database, domain.ArrowStateStopping, nil)
		answered := make(chan error, 1)
		go func() { answered <- w.run(t, shop) }()
		synctest.Wait()

		w.forget(database)

		err := <-answered
		require.ErrorIs(t, err, apperrors.ErrStateViolation)
		assertServiceFailed(t, err, database)
		assert.Empty(t, w.happened())
	})
}

func TestRunWithServices_TheServiceStopsAgainBeforeItCouldStart(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		w := newServicesWorld(names{shop: {database}})
		w.runtime.BeginServiceFn = func(context.Context, domain.Namespace) error {
			w.runtime.BeginServiceFn = w.beginService
			w.set(database, domain.ArrowStateStopping, nil)
			return apperrors.NewStateViolation("run", "stopping")
		}
		answered := make(chan error, 1)
		go func() { answered <- w.run(t, shop) }()
		synctest.Wait()

		w.end(database, stopped)

		require.NoError(t, <-answered)
		assert.Equal(t, []string{"service database", "start shop"}, w.happened())
	})
}

func TestRunWithServices_ARunThatIsRefusedStartsNoService(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}})
	taken := apperrors.NewPortTaken("SHOP_PORT", 8080)
	var checked, begun map[string]string
	w.runtime.CheckExecutionFn = func(_ context.Context, _ domain.Namespace, _ string, vars map[string]string) error {
		checked = vars
		return taken
	}
	w.runtime.BeginExecutionFn = func(ctx context.Context, ns domain.Namespace, method string, vars map[string]string) error {
		begun = vars
		return w.beginExecution(ctx, ns, method, vars)
	}
	chosen := map[string]string{"SHOP_PORT": "8080"}

	require.ErrorIs(t, w.RunWithServices(t.Context(), shop, chosen), taken)
	assert.Empty(t, w.happened())
	assert.Equal(t, chosen, checked)

	w.runtime.CheckExecutionFn = nil
	require.NoError(t, w.RunWithServices(t.Context(), shop, chosen))
	assert.Equal(t, []string{"service database", "start shop"}, w.happened())
	assert.Equal(t, chosen, begun)
}

func TestRunWithServices_GivesUpWhileTheServiceStops(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		w := newServicesWorld(names{shop: {cache, database}})
		w.set(database, domain.ArrowStateStopping, nil)
		ctx, giveUp := context.WithCancel(t.Context())
		answered := make(chan error, 1)
		go func() { answered <- w.RunWithServices(ctx, shop, nil) }()
		synctest.Wait()

		giveUp()

		require.ErrorIs(t, <-answered, context.Canceled)
		assert.Equal(t, []string{"service cache", "stop cache"}, w.happened())
	})
}

func TestRunWithServices_ServiceThatCannotStart(
	t *testing.T,
) {
	refuse := func(w *servicesWorld) {
		w.runtime.BeginServiceFn = func(ctx context.Context, ns domain.Namespace) error {
			if ns == database {
				return errRefused
			}
			return w.beginService(ctx, ns)
		}
	}
	testCases := []struct {
		name  string
		spoil func(w *servicesWorld)
		want  error
	}{
		{name: "it is refused", spoil: refuse, want: errRefused},
		{name: "it has no row", spoil: func(w *servicesWorld) {
			w.runtime.GetRuntimeFn = func(ctx context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
				if ns == database {
					return nil, nil
				}
				return w.row(ctx, ns)
			}
		}, want: apperrors.ErrStateViolation},
		{name: "it isn't ready", spoil: func(w *servicesWorld) { w.set(database, domain.ArrowStateInstalling, nil) }, want: apperrors.ErrStateViolation},
		{name: "its state is unreadable", spoil: func(w *servicesWorld) {
			w.runtime.GetRuntimeFn = func(ctx context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
				if ns == database {
					return nil, errRefused
				}
				return w.row(ctx, ns)
			}
		}, want: errRefused},
		{name: "it runs a method of its own", spoil: func(w *servicesWorld) {
			w.set(database, domain.ArrowStateRunning, &domainRuntime.Execution{Method: "backup"})
		}, want: apperrors.ErrStateViolation},
		{name: "its stop can't be followed", spoil: func(w *servicesWorld) {
			w.runtime.AwaitStoppedFn = func(_ context.Context, ns domain.Namespace) error {
				return map[domain.Namespace]error{database: errRefused}[ns]
			}
		}, want: errRefused},
		{name: "it is refused and its state is unreadable", spoil: func(w *servicesWorld) {
			w.set(database, domain.ArrowStateInstalling, nil)
			w.runtime.GetStateFn = func(ctx context.Context, ns domain.Namespace) (domain.ArrowState, error) {
				if ns == database {
					return "", errRefused
				}
				return w.state(ctx, ns)
			}
		}, want: errRefused},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newServicesWorld(names{shop: {cache, database}})
			tc.spoil(w)

			err := w.run(t, shop)

			require.ErrorIs(t, err, tc.want)
			assertServiceFailed(t, err, database)
			assert.Equal(t, []string{"service cache", "stop cache"}, w.happened())
		})
	}
}

func assertServiceFailed(
	t *testing.T,
	err error,
	service domain.Namespace,
) {
	t.Helper()
	require.ErrorIs(t, err, apperrors.ErrServiceFailed)
	code, _, detail := apperrors.Describe(err)
	assert.Equal(t, "service_failed", code)
	assert.Equal(t, map[string]any{"namespaces": []string{service.String()}}, detail)
}

func TestRunWithServices_ServiceThatIsNotInstalled(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {cache, "github.com/acme/gone"}})

	err := w.run(t, shop)

	require.ErrorIs(t, err, apperrors.ErrNotFound)
	assertServiceFailed(t, err, "github.com/acme/gone")
	assert.Empty(t, w.happened())
}

func TestRunWithServices_ArrowThatCannotBegin(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}})

	w.runtime.BeginExecutionFn = func(context.Context, domain.Namespace, string, map[string]string) error { return errRefused }

	err := w.run(t, shop)

	require.ErrorIs(t, err, errRefused)
	assert.Equal(t, []string{"service database", "stop database"}, w.happened())
}

func TestRunWithServices_ArrowThatEndsAtOnce(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}})
	failed := domainRuntime.Return{Method: domain.MethodExecute, Outcome: domainRuntime.ExecutionOutcomeFailed}

	w.runtime.BeginExecutionFn = func(ctx context.Context, ns domain.Namespace, method string, vars map[string]string) error {
		defer w.end(shop, failed)
		return w.beginExecution(ctx, ns, method, vars)
	}

	require.NoError(t, w.run(t, shop))

	assert.Equal(t, []string{"service database", "start shop", "stop database"}, w.happened())
}

func TestRunWithServices_UnreadableRowsStartNothing(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		spoil func(w *servicesWorld)
	}{
		{name: "the arrow's services", spoil: func(w *servicesWorld) {
			w.graph.ServicesFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return nil, errRefused }
		}},
		{name: "a service's own services", spoil: func(w *servicesWorld) {
			w.graph.ServicesFn = func(ctx context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
				if ns == database {
					return nil, errRefused
				}
				return w.servicesNamed(ctx, ns)
			}
		}},
		{name: "the arrow's state", spoil: func(w *servicesWorld) {
			w.runtime.GetRuntimeFn = func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) { return nil, errRefused }
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newServicesWorld(names{shop: {database}})
			tc.spoil(w)

			err := w.run(t, shop)

			require.ErrorIs(t, err, errRefused)
			assert.Empty(t, w.happened())
		})
	}
}

func TestRunWithServices_AnotherRunEndsMeanwhile(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}, database: {disk}})
	w.runtime.AwaitStoppedFn = func(ctx context.Context, ns domain.Namespace) error {
		w.end(blog, stopped)
		return w.awaitStopped(ctx, ns)
	}

	require.NoError(t, w.run(t, shop))

	assert.Equal(t, []string{"service disk", "service database", "start shop"}, w.happened())
}

func TestRunWithServices_TwoArrowsAtTheSameMoment(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}, blog: {database}})

	require.NoError(t, errors.Join(together(
		func() error { return w.run(t, shop) },
		func() error { return w.run(t, blog) },
	)...))

	assert.ElementsMatch(t, []string{"service database", "start shop", "start blog"}, w.happened())
	assert.Equal(t, "service database", w.happened()[0])

	together(
		func() error { w.end(shop, stopped); return nil },
		func() error { w.end(blog, stopped); return nil },
	)

	assert.Equal(t, "stop database", w.happened()[3])
	assert.Len(t, w.happened(), 4)
}

func together(
	calls ...func() error,
) []error {
	failures := make([]error, len(calls))
	wg := sync.WaitGroup{}
	for i, call := range calls {
		wg.Go(func() { failures[i] = call() })
	}
	wg.Wait()
	return failures
}

func TestOnRuntimeEnded_StopsWhatNothingNeeds(
	t *testing.T,
) {
	testCases := []struct {
		name string
		last domainRuntime.Return
	}{
		{name: "stopped", last: stopped},
		{name: "ended by itself", last: domainRuntime.Return{Method: domain.MethodExecute, Outcome: domainRuntime.ExecutionOutcomeSuccess}},
		{name: "failed", last: domainRuntime.Return{Method: domain.MethodExecute, Outcome: domainRuntime.ExecutionOutcomeFailed}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newServicesWorld(names{shop: {database}, database: {disk}, blog: {database}})
			require.NoError(t, w.run(t, shop))

			w.end(shop, tc.last)
			assert.Equal(t, []string{"service disk", "service database", "start shop", "stop database"}, w.happened())

			w.end(database, stopped)
			assert.Equal(t, []string{"service disk", "service database", "start shop", "stop database", "stop disk"}, w.happened())
		})
	}
}

func TestOnRuntimeEnded_AStopThatFailedIsNotAskedAgain(
	t *testing.T,
) {
	w := newServicesWorld(names{shop: {database}})
	service := &domainRuntime.Execution{Method: domain.MethodExecute, Service: true}
	w.set(database, domain.ArrowStateRunning, service)

	w.OnRuntimeEnded(t.Context(), domainRuntime.ArrowRuntime{
		Ref: database, State: domain.ArrowStateRunning, Execution: service,
		LastReturn: &domainRuntime.Return{Method: domain.MethodStop, Outcome: domainRuntime.ExecutionOutcomeFailed},
	})

	assert.Empty(t, w.happened())
}

func TestOnRuntimeEnded_KeepsWhatAnotherArrowNeeds(
	t *testing.T,
) {
	needing := []domain.ArrowState{
		domain.ArrowStateRunning, domain.ArrowStateStopping, domain.ArrowStateDraining, domain.ArrowStateDetached,
	}
	for _, state := range needing {
		t.Run(string(state), func(t *testing.T) {
			w := newServicesWorld(names{shop: {database}, blog: {database.BareNamespace()}})
			w.set(blog, state, nil)
			require.NoError(t, w.run(t, shop))

			w.end(shop, stopped)

			assert.Equal(t, []string{"service database", "start shop"}, w.happened())
		})
	}
}

func TestStopUnneeded_WhatCannotBeReadIsKept(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		spoil func(w *servicesWorld)
	}{
		{name: "running services", spoil: func(w *servicesWorld) {
			w.runtime.ServiceRunsFn = func(context.Context) ([]domain.Namespace, error) { return nil, errRefused }
		}},
		{name: "dependents", spoil: func(w *servicesWorld) {
			w.graph.ServiceDependentsFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return nil, errRefused }
		}},
		{name: "a dependent's state", spoil: func(w *servicesWorld) {
			w.runtime.GetStateFn = func(context.Context, domain.Namespace) (domain.ArrowState, error) { return "", errRefused }
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newServicesWorld(names{shop: {database}})
			w.set(database, domain.ArrowStateRunning, &domainRuntime.Execution{Method: domain.MethodExecute, Service: true})
			tc.spoil(w)

			w.StopUnneeded(t.Context())

			assert.Empty(t, w.happened())
		})
	}
}

func TestStopUnneeded_OneThatCannotStopDoesNotKeepTheOthers(
	t *testing.T,
) {
	w := newServicesWorld(nil)
	service := &domainRuntime.Execution{Method: domain.MethodExecute, Service: true}
	w.set(cache, domain.ArrowStateRunning, service)
	w.set(database, domain.ArrowStateRunning, service)
	w.runtime.BeginStopFn = func(ctx context.Context, ns domain.Namespace) error {
		if ns == cache {
			return errRefused
		}
		return w.beginStop(ctx, ns)
	}

	w.StopUnneeded(t.Context())

	assert.Equal(t, []string{"stop database"}, w.happened())
}
