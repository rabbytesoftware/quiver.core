package lifecycle_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const row = domain.Namespace("github.com/user/app@stable")

func TestContainerNew_OnRuntimeEndedError(t *testing.T) {
	expected := errors.New("subscribe error")
	rt := &mocks.MockRuntime{
		OnRuntimeEndedFn: func(func(context.Context, domainRuntime.ArrowRuntime)) error {
			return expected
		},
	}

	err := lifecycle.New(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).Start()

	require.ErrorIs(t, err, expected)
}

const service = domain.Namespace("github.com/user/svc@v1")

func runningService(
	stopped *[]domain.Namespace,
) *mocks.MockRuntime {
	return &mocks.MockRuntime{
		ServiceRunsFn: func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{service}, nil },
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			*stopped = append(*stopped, ns)
			return nil
		},
	}
}

func TestLifecycle_Start_AnyEndStopsUnneededServices(
	t *testing.T,
) {
	var reaction func(context.Context, domainRuntime.ArrowRuntime)
	var stopped []domain.Namespace
	rt := runningService(&stopped)
	rt.OnRuntimeEndedFn = func(fn func(context.Context, domainRuntime.ArrowRuntime)) error {
		reaction = fn
		return nil
	}
	require.NoError(t, lifecycle.New(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).Start())
	require.NotNil(t, reaction)

	reaction(t.Context(), domainRuntime.ArrowRuntime{Ref: row})

	assert.Equal(t, []domain.Namespace{service}, stopped)
}

func TestLifecycle_StopUnneededServices(
	t *testing.T,
) {
	var stopped []domain.Namespace

	lifecycle.New(&mocks.MockArrow{}, runningService(&stopped), &mocks.MockGraph{}).StopUnneededServices(t.Context())

	assert.Equal(t, []domain.Namespace{service}, stopped)
}

func TestLifecycle_Methods(
	t *testing.T,
) {
	entries := []domain.MethodEntry{{Name: "backup"}}
	rt := &mocks.MockRuntime{MethodsFn: func(domain.Arrow) []domain.MethodEntry { return entries }}

	got, err := lifecycle.New(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).Methods(t.Context(), domain.Arrow{Namespace: row})

	require.NoError(t, err)
	assert.Equal(t, entries, got)
}

func TestLifecycle_VerbsReachTheRuntime(t *testing.T) {
	var calls []string
	record := func(call string) { calls = append(calls, call) }
	a := &mocks.MockArrow{
		ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return true, nil },
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
	}
	rt := &mocks.MockRuntime{
		BeginInstallFn: func(context.Context, domain.Namespace, map[string]string) error {
			record("install")
			return nil
		},
		BeginUninstallFn: func(context.Context, domain.Namespace, map[string]string) error {
			record("uninstall")
			return nil
		},
		BeginExecutionFn: func(_ context.Context, _ domain.Namespace, method string, _ map[string]string) error {
			record(method)
			return nil
		},
		BeginStopFn: func(context.Context, domain.Namespace) error {
			record("stop")
			return nil
		},
		ForgetFn: func(context.Context, domain.Namespace) error {
			record("forget")
			return nil
		},
	}
	lc := lifecycle.New(a, rt, &mocks.MockGraph{})
	ctx := context.Background()

	began, err := lc.Install(ctx, row, nil)
	require.NoError(t, err)
	assert.True(t, began)
	require.NoError(t, lc.Uninstall(ctx, row, nil))
	require.NoError(t, lc.Execute(ctx, row, domain.MethodExecute, nil))
	started, err := lc.Update(ctx, row, nil)
	require.NoError(t, err)
	assert.True(t, started, "a row outside the bracket runs the update method")
	require.NoError(t, lc.Stop(ctx, row))
	require.NoError(t, lc.Reset(ctx, row))

	assert.Equal(t, []string{"install", "uninstall", domain.MethodExecute, domain.MethodUpdate, "stop", "forget"}, calls)
}

func TestLifecycle_Recheck_AdvancesARowNothingIsInstalledFrom(t *testing.T) {
	target := domain.Available{Ref: "stable", Commit: "c2"}
	var advanced []domain.Available
	a := &mocks.MockArrow{
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
		CheckAvailableFn: func(context.Context, domain.Namespace) (*domain.Available, error) { return &target, nil },
		AdvanceFn: func(_ context.Context, _ domain.Namespace, got domain.Available) error {
			advanced = append(advanced, got)
			return nil
		},
	}

	_, err := lifecycle.New(a, &mocks.MockRuntime{}, &mocks.MockGraph{}).Recheck(context.Background(), row)

	require.NoError(t, err)
	assert.Equal(t, []domain.Available{target}, advanced)
}

func TestLifecycle_NothingSettling_HoldsNoBadgeAndDrainsAtOnce(t *testing.T) {
	lc := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})

	assert.False(t, lc.Settling(row))
	assert.False(t, lc.HoldBadge(row))
	_, updating := lc.UpdateTarget(row)
	assert.False(t, updating)
	require.NoError(t, lc.Drain(context.Background()))
}

func TestLifecycle_LooksForAppsFirst(
	t *testing.T,
) {
	var calls []string
	rt := &mocks.MockRuntime{
		LookForAppsFn: func(
			context.Context,
		) {
			calls = append(calls, "look")
		},
		BeginUninstallFn: func(
			context.Context,
			domain.Namespace,
			map[string]string,
		) error {
			calls = append(calls, "uninstall")
			return nil
		},
		BeginExecutionFn: func(
			_ context.Context,
			_ domain.Namespace,
			method string,
			_ map[string]string,
		) error {
			calls = append(calls, method)
			return nil
		},
	}
	lc := lifecycle.New(&mocks.MockArrow{}, rt, &mocks.MockGraph{})

	require.NoError(t, lc.Execute(t.Context(), row, domain.MethodExecute, nil))
	_, err := lc.Update(t.Context(), row, nil)
	require.NoError(t, err)
	require.NoError(t, lc.Uninstall(t.Context(), row, nil))

	assert.Equal(t, []string{"look", domain.MethodExecute, "look", domain.MethodUpdate, "look", "uninstall"}, calls)
}

func TestLifecycle_Update_WaitsUntilTheRouterClosedThePorts(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		router := newSlowRouter()
		s := servingBehind(t, router)
		synctest.Wait()
		updated := make(chan error, 1)
		go func() { updated <- s.Execute(t.Context(), row, domain.MethodUpdate, nil) }()
		synctest.Wait()

		assert.Empty(t, updated, "the router hasn't answered yet")
		close(router.answers)

		require.NoError(t, <-updated)
		synctest.Wait()
		run, err := s.runtime.GetRuntime(t.Context(), row)
		require.NoError(t, err)
		assert.Equal(t, domain.MethodUpdate, run.LastReturn.Method)
	})
}
