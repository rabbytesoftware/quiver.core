package parent_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parent"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	extensionNs = domain.Namespace("github.com/user/theme@stable")
	app         = domain.Namespace("github.com/user/app")
	stable      = app + "@stable"
	nightly     = app + "@nightly"
	beta        = app + "@beta"
	neighbour   = app + "/other@stable"
)

func version(
	ns domain.Namespace,
	kind string,
	usedAt int64,
) domain.Arrow {
	return domain.Arrow{Namespace: ns, Extending: domain.Extending{Extensions: []domain.ExtensionType{{Key: kind}}}, LastUsedAt: time.Unix(usedAt, 0)}
}

func extension() *domain.Arrow {
	return &domain.Arrow{
		Namespace: extensionNs,
		Extending: domain.Extending{Extends: &domain.Extends{Arrow: app, Type: "theme"}},
		Resolved:  domain.Resolved{Ref: "v1"},
	}
}

type states map[domain.Namespace]domain.ArrowState

func (s states) of(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	return s[ns], nil
}

func TestPlace(
	t *testing.T,
) {
	ready := domain.ArrowStateReady
	testCases := []struct {
		name    string
		row     *domain.Arrow
		library []domain.Arrow
		states  states
		want    domain.Namespace
		wantErr error
	}{
		{name: "an ordinary arrow", row: &domain.Arrow{Namespace: extensionNs}},
		{name: "no row", row: nil},
		{name: "the only version", row: extension(), library: []domain.Arrow{version(stable, "theme", 1)}, states: states{stable: ready}, want: stable},
		{
			name: "the one used last", row: extension(),
			library: []domain.Arrow{version(stable, "theme", 1), version(nightly, "theme", 2)}, states: states{stable: ready, nightly: ready}, want: nightly,
		},
		{
			name: "the one that accepts it", row: extension(),
			library: []domain.Arrow{version(stable, "theme", 1), version(nightly, "addon", 2)}, states: states{stable: ready, nightly: ready}, want: stable,
		},
		{
			name: "only installed ones count", row: extension(),
			library: []domain.Arrow{version(stable, "theme", 1), version(nightly, "theme", 2), version(beta, "theme", 3)},
			states:  states{stable: domain.ArrowStateRunning, nightly: domain.ArrowStateUninstalling, beta: domain.ArrowStateInstalling}, want: stable,
		},
		{name: "none installed", row: extension(), library: []domain.Arrow{version(stable, "theme", 1)}, wantErr: apperrors.ErrExtensionParentMissing},
		{name: "another arrow of the repository", row: extension(), library: []domain.Arrow{version(neighbour, "theme", 1)}, states: states{neighbour: ready}, wantErr: apperrors.ErrExtensionParentMissing},
		{name: "none accepts it", row: extension(), library: []domain.Arrow{version(stable, "addon", 1)}, states: states{stable: ready}, wantErr: apperrors.ErrExtensionNotAccepted},
		{name: "its install runs already", row: extension(), states: states{extensionNs: domain.ArrowStateInstalling}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var placed domain.Namespace
			arrow := &mocks.MockArrow{
				GetFn:            func(context.Context, domain.Namespace) (*domain.Arrow, error) { return tc.row, nil },
				ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) { return tc.library, nil },
			}
			graph := &mocks.MockGraph{PlaceExtensionFn: func(_ context.Context, _, in domain.Namespace) error {
				placed = in
				return nil
			}}
			parents := parent.New(arrow, &mocks.MockRuntime{GetStateFn: tc.states.of}, graph, bracket.NewTargets())

			err := parents.Place(context.Background(), extensionNs)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, placed)
		})
	}
}

func TestPlace_TheParentLeavesMeanwhile(
	t *testing.T,
) {
	asked := 0
	arrow := &mocks.MockArrow{
		GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) { return extension(), nil },
		ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
			return []domain.Arrow{version(stable, "theme", 1)}, nil
		},
	}
	runtime := &mocks.MockRuntime{GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
		if ns != stable {
			return domain.ArrowStateAbsent, nil
		}
		asked++
		if asked == 1 {
			return domain.ArrowStateReady, nil
		}
		return domain.ArrowStateUninstalling, nil
	}}
	graph := &mocks.MockGraph{PlaceExtensionFn: func(context.Context, domain.Namespace, domain.Namespace) error {
		t.Error("must not be placed")
		return nil
	}}

	err := parent.New(arrow, runtime, graph, bracket.NewTargets()).Place(context.Background(), extensionNs)

	assert.ErrorIs(t, err, apperrors.ErrExtensionParentMissing)
}

func TestPlace_PassesOnErrors(
	t *testing.T,
) {
	boom := errors.New("disk")
	failAt := func(n int) func(context.Context, domain.Namespace) (domain.ArrowState, error) {
		return func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			n--
			if n < 0 {
				return "", boom
			}
			return domain.ArrowStateReady, nil
		}
	}
	testCases := []struct {
		name     string
		getErr   error
		listErr  error
		stateFn  func(context.Context, domain.Namespace) (domain.ArrowState, error)
		placeErr error
	}{
		{name: "the row", getErr: boom, stateFn: failAt(9)},
		{name: "its state", stateFn: failAt(0)},
		{name: "the library", listErr: boom, stateFn: failAt(9)},
		{name: "the state of a version", stateFn: failAt(1)},
		{name: "the state of the chosen one", stateFn: failAt(2)},
		{name: "the edge", placeErr: boom, stateFn: failAt(9)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := &mocks.MockArrow{
				GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) { return extension(), tc.getErr },
				ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
					return []domain.Arrow{version(stable, "theme", 1)}, tc.listErr
				},
			}
			graph := &mocks.MockGraph{PlaceExtensionFn: func(context.Context, domain.Namespace, domain.Namespace) error { return tc.placeErr }}

			err := parent.New(arrow, &mocks.MockRuntime{GetStateFn: tc.stateFn}, graph, bracket.NewTargets()).Place(context.Background(), extensionNs)

			assert.ErrorIs(t, err, boom)
		})
	}
}

func TestPlace_WaitsForTheParentsBracket(
	t *testing.T,
) {
	brackets := bracket.NewTargets()
	closeBracket, err := brackets.Open(context.Background(), stable)
	require.NoError(t, err)
	defer closeBracket()
	arrow := &mocks.MockArrow{
		GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) { return extension(), nil },
		ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
			return []domain.Arrow{version(stable, "theme", 1)}, nil
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = parent.New(arrow, &mocks.MockRuntime{GetStateFn: states{stable: domain.ArrowStateReady}.of}, &mocks.MockGraph{}, brackets).Place(ctx, extensionNs)

	assert.ErrorIs(t, err, context.Canceled)
}

func TestRelease(
	t *testing.T,
) {
	boom := errors.New("disk")
	testCases := []struct {
		name     string
		state    domain.ArrowState
		stateErr error
		want     bool
	}{
		{name: "it is gone", state: domain.ArrowStateAbsent, want: true},
		{name: "it was never there", want: true},
		{name: "it is being installed again", state: domain.ArrowStateInstalling},
		{name: "it stayed", state: domain.ArrowStateReady},
		{name: "nobody can tell", stateErr: boom},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			released := false
			runtime := &mocks.MockRuntime{GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
				return tc.state, tc.stateErr
			}}
			graph := &mocks.MockGraph{ReleaseExtensionFn: func(context.Context, domain.Namespace) error {
				released = true
				return nil
			}}

			err := parent.New(&mocks.MockArrow{}, runtime, graph, bracket.NewTargets()).Release(context.Background(), extensionNs)

			require.ErrorIs(t, err, tc.stateErr)
			assert.Equal(t, tc.want, released)
		})
	}
}

func TestRelease_GivesUpWithItsCaller(
	t *testing.T,
) {
	brackets := bracket.NewTargets()
	closeBracket, err := brackets.Open(context.Background(), extensionNs)
	require.NoError(t, err)
	defer closeBracket()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = parent.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, brackets).Release(ctx, extensionNs)

	assert.ErrorIs(t, err, context.Canceled)
}
