package deps

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type leaving func(
	d Deps,
	ns domain.Namespace,
) error

type twoVersions struct {
	mu     sync.Mutex
	states map[domain.Namespace]domain.ArrowState
}

func bothReady() *twoVersions {
	return &twoVersions{states: map[domain.Namespace]domain.ArrowState{
		javaOld: domain.ArrowStateReady,
		javaNew: domain.ArrowStateReady,
	}}
}

func bothAtOnce(
	d Deps,
	first leaving,
	second leaving,
) []error {
	errs := make([]error, 2)
	both := sync.WaitGroup{}
	both.Go(func() { errs[0] = first(d, javaOld) })
	both.Go(func() { errs[1] = second(d, javaNew) })
	both.Wait()
	return errs
}

func (v *twoVersions) setState(
	ns domain.Namespace,
	state domain.ArrowState,
) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.states[ns] = state
}

func (v *twoVersions) stateOf(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.states[ns], nil
}

func (v *twoVersions) deps() Deps {
	arrow := &mocks.MockArrow{
		ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
			return []domain.Arrow{{Namespace: javaOld}, {Namespace: javaNew}}, nil
		},
		RemoveFn: func(_ context.Context, ns domain.Namespace) error {
			v.setState(ns, domain.ArrowStateAbsent)
			return nil
		},
	}
	runtime := &mocks.MockRuntime{
		GetStateFn: v.stateOf,
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			v.setState(ns, domain.ArrowStateUninstalling)
			return nil
		},
	}
	graph := &mocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return []domain.Namespace{stableRow}, nil
		},
	}
	return New(arrow, runtime, graph, nil, nil, nil, withdrawNothing, nil)
}

func TestLeaving_TheLastTwoVersionsAtOnce_OneStays(
	t *testing.T,
) {
	uninstall := func(d Deps, ns domain.Namespace) error { return d.Uninstall(context.Background(), ns, nil) }
	remove := func(d Deps, ns domain.Namespace) error { return d.Remove(context.Background(), ns) }
	tests := []struct {
		name   string
		first  leaving
		second leaving
	}{
		{name: "both uninstalled", first: uninstall, second: uninstall},
		{name: "one uninstalled, one removed", first: uninstall, second: remove},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := bothAtOnce(bothReady().deps(), tt.first, tt.second)

			assert.True(t, (errs[0] == nil) != (errs[1] == nil))
			assert.ErrorIs(t, errors.Join(errs...), apperrors.ErrDependentsExist)
		})
	}
}

type removal struct {
	catalogErr error
	readErr    error
	row        *domainRuntime.ArrowRuntime
	dependents []domain.Namespace
	removed    []domain.Namespace
}

func (r *removal) deps() Deps {
	arrow := &mocks.MockArrow{
		ResolveCataloguedFn: func(context.Context, domain.Namespace) (domain.Namespace, error) {
			return javaOld, r.catalogErr
		},
		RemoveFn: func(_ context.Context, ns domain.Namespace) error {
			r.removed = append(r.removed, ns)
			return nil
		},
	}
	runtime := &mocks.MockRuntime{
		GetRuntimeFn: func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return r.row, r.readErr
		},
	}
	graph := &mocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return r.dependents, nil },
	}
	return New(arrow, runtime, graph, nil, nil, nil, withdrawNothing, nil)
}

func TestRemove(
	t *testing.T,
) {
	broken := errors.New("disk full")
	rest := &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}
	running := &domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning}
	beside := &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady, SideRun: &domainRuntime.Execution{Method: "backup"}}
	tests := []struct {
		name  string
		given removal
		want  error
	}{
		{name: "only in the catalog"},
		{name: "installed and at rest", given: removal{row: rest}},
		{name: "running", given: removal{row: running}, want: apperrors.ErrStateViolation},
		{name: "a method still runs beside it", given: removal{row: beside}, want: apperrors.ErrMethodRunning},
		{name: "needed", given: removal{row: rest, dependents: []domain.Namespace{stableRow}}, want: apperrors.ErrDependentsExist},
		{name: "not in the catalog", given: removal{catalogErr: apperrors.ErrNotFound}, want: apperrors.ErrNotFound},
		{name: "a runtime that can't be read", given: removal{readErr: broken}, want: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.given.deps().Remove(context.Background(), javaOld.BareNamespace())

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.want == nil, len(tt.given.removed) == 1)
		})
	}
}

func TestRuntimeUninstall_SuccessWhenNoDependents(
	t *testing.T,
) {
	beginCalled := false
	g := &mocks.MockGraph{}
	rt := &mocks.MockRuntime{
		BeginUninstallFn: func(_ context.Context, _ domain.Namespace, _ map[string]string) error {
			beginCalled = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, g)

	err := uc.Uninstall(context.Background(), "test/arrow@v1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !beginCalled {
		t.Fatal("expected BeginUninstall to be called")
	}
}

func TestUninstall_NamesTheDependents(
	t *testing.T,
) {
	dependents := []domain.Namespace{"github.com/acme/site@stable", "github.com/acme/shop@stable"}
	g := &mocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return dependents, nil
		},
	}

	err := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, g).Uninstall(t.Context(), "test/arrow@v1", nil)

	require.ErrorIs(t, err, apperrors.ErrDependentsExist)
	var affected *apperrors.AffectedArrowsError
	require.ErrorAs(t, err, &affected)
	assert.Equal(t, map[string]any{
		"namespaces": []string{"github.com/acme/shop@stable", "github.com/acme/site@stable"},
	}, affected.Detail())
}

func TestUninstall_DependentsUnreadable(
	t *testing.T,
) {
	broken := errors.New("store error")
	g := &mocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return nil, broken
		},
	}

	err := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, g).Uninstall(t.Context(), "test/arrow@v1", nil)

	assert.ErrorIs(t, err, broken)
	assert.NotErrorIs(t, err, apperrors.ErrDependentsExist)
}

type unreadRemoval struct {
	unsettled error
	readErr   error
	want      error
	removed   []domain.Namespace
}

func (r unreadRemoval) runtime() *mocks.MockRuntime {
	rt := &mocks.MockRuntime{GetRuntimeFn: func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return nil, r.readErr
	}}
	rt.SettleFn = func(
		context.Context,
		domain.Namespace,
	) error {
		return r.unsettled
	}
	return rt
}

func (r unreadRemoval) check(
	t *testing.T,
) {
	removed := []domain.Namespace(nil)
	arrow := &mocks.MockArrow{RemoveFn: func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		removed = append(removed, ns)
		return nil
	}}
	graph := &mocks.MockGraph{GetDependentsFn: func(
		context.Context,
		domain.Namespace,
	) ([]domain.Namespace, error) {
		return []domain.Namespace{stableRow}, nil
	}}

	err := newUC(arrow, r.runtime(), graph).deps.Remove(t.Context(), javaOld)

	require.ErrorIs(t, err, r.want)
	assert.Equal(t, r.removed, removed)
}

func TestRemove_AStateNobodyCanRead_DoesNotKeepTheArrow(
	t *testing.T,
) {
	unreadable := apperrors.NewAffectedArrows(apperrors.ErrStateUnreadable, []domain.Namespace{javaOld})
	tests := map[string]unreadRemoval{
		"it is needed and can't be read":         {nil, unreadable, nil, []domain.Namespace{javaOld}},
		"it can't be settled or read":            {assert.AnError, unreadable, nil, []domain.Namespace{javaOld}},
		"it can't be settled yet":                {assert.AnError, nil, assert.AnError, nil},
		"it can be read, and something needs it": {nil, nil, apperrors.ErrDependentsExist, nil},
	}
	for name, tc := range tests {
		t.Run(name, tc.check)
	}
}

func TestRemove_WhatItsLastRunLeftStillRuns_IsRefused(
	t *testing.T,
) {
	rt := &mocks.MockRuntime{MockRemnant: mocks.MockRemnant{RequireEndedFn: func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		return apperrors.NewProgramLeft(ns, 5000)
	}}}

	err := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).deps.Remove(t.Context(), javaOld)

	require.ErrorIs(t, err, apperrors.ErrProgramLeft)
}
