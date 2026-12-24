package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	stableRow  = domain.Namespace("github.com/u/r@stable")
	nightlyRow = domain.Namespace("github.com/u/r@nightly")
	steam      = domain.Namespace("github.com/valve/steamcmd@stable")
	javaOld    = domain.Namespace("github.com/u/java@v17")
	javaNew    = domain.Namespace("github.com/u/java@v21")
	redis      = domain.Namespace("github.com/u/redis@stable")
)

func TestTargetDeps_Compare(
	t *testing.T,
) {
	tests := []struct {
		name    string
		current []domain.Namespace
		target  []domain.Namespace
		want    TargetChange
		wantErr error
	}{
		{
			name:    "nothing changes",
			current: []domain.Namespace{steam, javaOld},
			target:  []domain.Namespace{javaOld, steam},
			want:    TargetChange{Added: []domain.Namespace{}, Retired: []domain.Namespace{}},
		},
		{
			name:    "one more, one less",
			current: []domain.Namespace{steam, javaOld},
			target:  []domain.Namespace{steam, redis},
			want:    TargetChange{Added: []domain.Namespace{redis}, Retired: []domain.Namespace{javaOld}},
		},
		{
			name:    "another version of the same one",
			current: []domain.Namespace{steam, javaOld},
			target:  []domain.Namespace{steam, javaNew},
			want:    TargetChange{Added: []domain.Namespace{javaNew}, Retired: []domain.Namespace{javaOld}},
		},
		{
			name:    "another version of the arrow itself",
			current: []domain.Namespace{},
			target:  []domain.Namespace{"github.com/u/r@v1"},
			want:    TargetChange{Added: []domain.Namespace{"github.com/u/r@v1"}, Retired: []domain.Namespace{}},
		},
		{name: "the new version itself", target: []domain.Namespace{nightlyRow}, wantErr: apperrors.ErrInvalidManifest},
		{name: "the version that goes away", target: []domain.Namespace{stableRow}, wantErr: apperrors.ErrInvalidManifest},
		{name: "the arrow without a version", target: []domain.Namespace{"github.com/u/r"}, wantErr: apperrors.ErrInvalidManifest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			declared := map[domain.Namespace][]domain.Namespace{stableRow: tt.current, nightlyRow: tt.target}
			graph := &mocks.MockGraph{
				DeclaredFn: namesOf(declared),
			}

			got, err := NewTargetDeps(&mocks.MockArrow{}, &mocks.MockRuntime{}, graph).Compare(
				&domain.Arrow{Namespace: stableRow},
				&domain.Arrow{Namespace: nightlyRow},
			)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func namesOf(
	declared map[domain.Namespace][]domain.Namespace,
) func(arrow *domain.Arrow) []domain.Namespace {
	return func(arrow *domain.Arrow) []domain.Namespace {
		return declared[arrow.Namespace]
	}
}

type retiring struct {
	row         *domain.Arrow
	rowErr      error
	nameErr     error
	needed      []domain.Namespace
	neededErr   error
	state       domain.ArrowState
	stateErr    error
	beginErr    error
	uninstalled []domain.Namespace
	stopped     []domain.Namespace
}

func (r *retiring) targetDeps() TargetDeps {
	return NewTargetDeps(
		&mocks.MockArrow{
			ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
				return ns, r.nameErr
			},
			GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) { return r.row, r.rowErr },
		},
		&mocks.MockRuntime{
			GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return r.state, r.stateErr },
			BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
				r.uninstalled = append(r.uninstalled, ns)
				return r.beginErr
			},
			BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
				r.stopped = append(r.stopped, ns)
				return r.beginErr
			},
		},
		&mocks.MockGraph{
			VersionDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
				return r.needed, r.neededErr
			},
		},
	)
}

func TestTargetDeps_Retire(
	t *testing.T,
) {
	broken := errors.New("disk full")
	dependency := &domain.Arrow{Namespace: javaOld}
	tests := []struct {
		name        string
		given       retiring
		uninstalled []domain.Namespace
		stopped     []domain.Namespace
		wantErr     error
	}{
		{
			name:        "installed",
			given:       retiring{row: dependency, state: domain.ArrowStateReady},
			uninstalled: []domain.Namespace{javaOld},
		},
		{
			name:        "installed, with something newer known",
			given:       retiring{row: dependency, state: domain.ArrowStateOutdated},
			uninstalled: []domain.Namespace{javaOld},
		},
		{
			name:    "running",
			given:   retiring{row: dependency, state: domain.ArrowStateRunning},
			stopped: []domain.Namespace{javaOld},
		},
		{name: "being uninstalled already", given: retiring{row: dependency, state: domain.ArrowStateUninstalling}},
		{name: "not installed", given: retiring{row: dependency, state: domain.ArrowStateAbsent}},
		{name: "no row", given: retiring{rowErr: apperrors.ErrNotFound, state: domain.ArrowStateReady}},
		{name: "no name", given: retiring{nameErr: apperrors.ErrNotFound, state: domain.ArrowStateReady}},
		{
			name:  "asked for by the person",
			given: retiring{row: &domain.Arrow{Namespace: javaOld, UserInstalled: true}, state: domain.ArrowStateReady},
		},
		{
			name:  "needed by another arrow",
			given: retiring{row: dependency, needed: []domain.Namespace{redis}, state: domain.ArrowStateReady},
		},
		{name: "a name that can't be read", given: retiring{nameErr: broken}, wantErr: broken},
		{name: "a row that can't be read", given: retiring{rowErr: broken}, wantErr: broken},
		{name: "dependents that can't be read", given: retiring{row: dependency, neededErr: broken}, wantErr: broken},
		{name: "a state that can't be read", given: retiring{row: dependency, stateErr: broken}, wantErr: broken},
		{
			name:        "an uninstall that can't begin",
			given:       retiring{row: dependency, state: domain.ArrowStateReady, beginErr: broken},
			uninstalled: []domain.Namespace{javaOld},
			wantErr:     broken,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.given.targetDeps().Retire(context.Background(), []domain.Namespace{javaOld})

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.uninstalled, tt.given.uninstalled)
			assert.Equal(t, tt.stopped, tt.given.stopped)
		})
	}
}

func TestTargetDeps_Retire_OneFailureHoldsNoOtherUp(
	t *testing.T,
) {
	broken := errors.New("busy")
	given := retiring{row: &domain.Arrow{}, state: domain.ArrowStateReady, beginErr: broken}

	err := given.targetDeps().Retire(context.Background(), []domain.Namespace{javaOld, redis})

	require.ErrorIs(t, err, broken)
	assert.Equal(t, []domain.Namespace{javaOld, redis}, given.uninstalled)
}
