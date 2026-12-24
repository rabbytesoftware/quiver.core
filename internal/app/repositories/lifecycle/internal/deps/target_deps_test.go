package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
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
			name:    "what the graph says changed",
			current: []domain.Namespace{javaOld},
			target:  []domain.Namespace{javaNew},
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
				DiffDepsFn: func(old, new *domain.Arrow) models.DepDiff {
					return models.DepDiff{Added: declared[new.Namespace], Removed: declared[old.Namespace]}
				},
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
	versions    []domain.Namespace
	versionsErr error
	needed      map[domain.Namespace][]domain.Namespace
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
			ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
				rows := make([]domain.Arrow, len(r.versions))
				for i, ns := range r.versions {
					rows[i] = domain.Arrow{Namespace: ns}
				}
				return rows, r.versionsErr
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
			GetDependentsFn: func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
				return r.needed[ns], r.neededErr
			},
		},
	)
}

func TestTargetDeps_Retire(
	t *testing.T,
) {
	broken := errors.New("disk full")
	dependency := &domain.Arrow{Namespace: javaOld}
	java := javaOld.BareNamespace()
	tests := []struct {
		name        string
		given       retiring
		declared    domain.Namespace
		uninstalled []domain.Namespace
		stopped     []domain.Namespace
		wantErr     error
	}{
		{
			name:        "installed",
			given:       retiring{row: dependency, state: domain.ArrowStateReady},
			declared:    javaOld,
			uninstalled: []domain.Namespace{javaOld},
		},
		{
			name:        "installed, with something newer known",
			given:       retiring{row: dependency, state: domain.ArrowStateOutdated},
			declared:    javaOld,
			uninstalled: []domain.Namespace{javaOld},
		},
		{
			name:     "running",
			given:    retiring{row: dependency, state: domain.ArrowStateRunning},
			declared: javaOld,
			stopped:  []domain.Namespace{javaOld},
		},
		{
			name:        "another version of it is needed",
			given:       retiring{row: dependency, needed: map[domain.Namespace][]domain.Namespace{javaNew: {redis}}, state: domain.ArrowStateReady},
			declared:    javaOld,
			uninstalled: []domain.Namespace{javaOld},
		},
		{
			name: "named without a version, only what nothing needs goes",
			given: retiring{
				row:      dependency,
				versions: []domain.Namespace{javaNew, javaOld, "github.com/u/java/tools@v17"},
				needed:   map[domain.Namespace][]domain.Namespace{javaNew: {redis}},
				state:    domain.ArrowStateReady,
			},
			declared:    java,
			uninstalled: []domain.Namespace{javaOld},
		},
		{
			name:     "being uninstalled already",
			given:    retiring{row: dependency, state: domain.ArrowStateUninstalling},
			declared: javaOld,
		},
		{name: "not installed", given: retiring{row: dependency, state: domain.ArrowStateAbsent}, declared: javaOld},
		{name: "no row", given: retiring{rowErr: apperrors.ErrNotFound, state: domain.ArrowStateReady}, declared: javaOld},
		{name: "no name", given: retiring{nameErr: apperrors.ErrNotFound, state: domain.ArrowStateReady}, declared: javaOld},
		{
			name:     "asked for by the person",
			given:    retiring{row: &domain.Arrow{Namespace: javaOld, UserInstalled: true}, state: domain.ArrowStateReady},
			declared: javaOld,
		},
		{
			name:     "needed by another arrow",
			given:    retiring{row: dependency, needed: map[domain.Namespace][]domain.Namespace{javaOld: {redis}}, state: domain.ArrowStateReady},
			declared: javaOld,
		},
		{
			name:     "still installing",
			given:    retiring{row: dependency, state: domain.ArrowStateInstalling},
			declared: javaOld,
			wantErr:  apperrors.ErrStateViolation,
		},
		{name: "a name that can't be read", given: retiring{nameErr: broken}, declared: javaOld, wantErr: broken},
		{name: "versions that can't be read", given: retiring{versionsErr: broken}, declared: java, wantErr: broken},
		{name: "a row that can't be read", given: retiring{rowErr: broken}, declared: javaOld, wantErr: broken},
		{
			name:     "dependents that can't be read",
			given:    retiring{row: dependency, neededErr: broken},
			declared: javaOld,
			wantErr:  broken,
		},
		{
			name:     "a state that can't be read",
			given:    retiring{row: dependency, stateErr: broken},
			declared: javaOld,
			wantErr:  broken,
		},
		{
			name:        "an uninstall that can't begin",
			given:       retiring{row: dependency, state: domain.ArrowStateReady, beginErr: broken},
			declared:    javaOld,
			uninstalled: []domain.Namespace{javaOld},
			wantErr:     broken,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantLeft := []domain.Namespace{}
			if tt.wantErr != nil {
				wantLeft = []domain.Namespace{tt.declared}
			}

			left, err := tt.given.targetDeps().Retire(context.Background(), []domain.Namespace{tt.declared})

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, wantLeft, left)
			assert.Equal(t, tt.uninstalled, tt.given.uninstalled)
			assert.Equal(t, tt.stopped, tt.given.stopped)
		})
	}
}

func TestTargetDeps_Retire_OneFailureHoldsNoOtherUp(
	t *testing.T,
) {
	given := retiring{row: &domain.Arrow{}, state: domain.ArrowStateReady}
	targetDeps := given.targetDeps().(*targetDeps)
	broken := errors.New("busy")
	targetDeps.arrow.(*mocks.MockArrow).ResolveCataloguedFn = func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
		if ns == javaOld {
			return "", broken
		}
		return ns, nil
	}

	left, err := targetDeps.Retire(context.Background(), []domain.Namespace{javaOld, redis})

	require.ErrorIs(t, err, broken)
	assert.Equal(t, []domain.Namespace{javaOld}, left)
	assert.Equal(t, []domain.Namespace{redis}, given.uninstalled)
}
