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
)

type leaving func(
	d Deps,
	ns domain.Namespace,
) error

type twoVersions struct {
	mu     sync.Mutex
	states map[domain.Namespace]domain.ArrowState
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
	return New(arrow, runtime, graph, nil, nil, withdrawNothing, nil)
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
			versions := &twoVersions{states: map[domain.Namespace]domain.ArrowState{
				javaOld: domain.ArrowStateReady,
				javaNew: domain.ArrowStateReady,
			}}
			d := versions.deps()
			errs := make([]error, 2)
			both := sync.WaitGroup{}
			both.Go(func() { errs[0] = tt.first(d, javaOld) })
			both.Go(func() { errs[1] = tt.second(d, javaNew) })

			both.Wait()

			assert.True(t, (errs[0] == nil) != (errs[1] == nil))
			assert.ErrorIs(t, errors.Join(errs...), apperrors.ErrDependentsExist)
		})
	}
}

func TestRemove(
	t *testing.T,
) {
	broken := errors.New("disk full")
	tests := []struct {
		name       string
		catalogErr error
		stateErr   error
		state      domain.ArrowState
		dependents []domain.Namespace
		wantErr    error
	}{
		{name: "installed and at rest", state: domain.ArrowStateReady},
		{name: "running", state: domain.ArrowStateRunning, wantErr: apperrors.ErrStateViolation},
		{name: "needed", state: domain.ArrowStateReady, dependents: []domain.Namespace{stableRow}, wantErr: apperrors.ErrDependentsExist},
		{name: "not in the catalog", catalogErr: apperrors.ErrNotFound, wantErr: apperrors.ErrNotFound},
		{name: "a state that can't be read", stateErr: broken, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			removed := []domain.Namespace{}
			arrow := &mocks.MockArrow{
				ResolveCataloguedFn: func(context.Context, domain.Namespace) (domain.Namespace, error) {
					return javaOld, tt.catalogErr
				},
				RemoveFn: func(_ context.Context, ns domain.Namespace) error {
					removed = append(removed, ns)
					return nil
				},
			}
			runtime := &mocks.MockRuntime{
				GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return tt.state, tt.stateErr },
			}
			graph := &mocks.MockGraph{
				GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return tt.dependents, nil },
			}

			err := New(arrow, runtime, graph, nil, nil, withdrawNothing, nil).Remove(context.Background(), javaOld.BareNamespace())

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantErr == nil, len(removed) == 1)
		})
	}
}
