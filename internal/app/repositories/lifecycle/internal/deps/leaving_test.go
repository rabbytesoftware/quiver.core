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
	return newUC(arrow, runtime, graph).deps
}

func TestLeaving_TheLastTwoVersionsAtOnce_OneStays(
	t *testing.T,
) {
	uninstall := func(d Deps, ns domain.Namespace) error { return d.Uninstall(context.Background(), ns, nil) }

	errs := bothAtOnce(bothReady().deps(), uninstall, uninstall)

	assert.True(t, (errs[0] == nil) != (errs[1] == nil))
	assert.ErrorIs(t, errors.Join(errs...), apperrors.ErrDependentsExist)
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

func TestUninstall_KeptForTheFilesOfAnotherArrow_IsRefused(
	t *testing.T,
) {
	arrow := &mocks.MockArrow{ListRowsFn: func(context.Context) ([]domain.Namespace, error) {
		return []domain.Namespace{javaOld, stableRow}, nil
	}}
	runtime := &mocks.MockRuntime{GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		if ns != stableRow {
			return nil, nil
		}
		return &domainRuntime.ArrowRuntime{
			State: domain.ArrowStateReady, PendingDepSync: &domainRuntime.DepSyncInfo{KeptDeps: []domain.Namespace{javaOld}},
		}, nil
	}}
	runtime.BeginUninstallFn = func(context.Context, domain.Namespace, map[string]string) error {
		assert.Fail(t, "it was uninstalled")
		return nil
	}

	err := newUC(arrow, runtime, &mocks.MockGraph{}).Uninstall(t.Context(), javaOld, nil)

	require.ErrorIs(t, err, apperrors.ErrDependentsExist)
	_, _, detail := apperrors.Describe(err)
	assert.Equal(t, map[string]any{"namespaces": []string{stableRow.String()}}, detail)
}
