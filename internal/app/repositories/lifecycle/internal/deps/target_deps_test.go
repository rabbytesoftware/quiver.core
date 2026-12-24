package deps

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
		pending domainRuntime.DepSyncInfo
		current []domain.Namespace
		target  []domain.Namespace
		added   []domain.Namespace
		retired []domain.Namespace
		wantErr error
	}{
		{
			name:    "what the graph says changed",
			current: []domain.Namespace{javaOld},
			target:  []domain.Namespace{javaNew},
			added:   []domain.Namespace{javaNew},
			retired: []domain.Namespace{javaOld},
		},
		{
			name:   "another version of the arrow itself",
			target: []domain.Namespace{"github.com/u/r@v1"},
			added:  []domain.Namespace{"github.com/u/r@v1"},
		},
		{
			name: "what an earlier update left behind",
			pending: domainRuntime.DepSyncInfo{
				AddedDeps: []domain.Namespace{javaNew}, LeftDeps: []domain.Namespace{javaOld}, KeptDeps: []domain.Namespace{redis, javaNew},
			},
			target:  []domain.Namespace{javaNew},
			added:   []domain.Namespace{javaNew},
			retired: []domain.Namespace{javaOld, redis},
		},
		{name: "the new version itself", target: []domain.Namespace{nightlyRow}, wantErr: apperrors.ErrInvalidManifest},
		{name: "the version that goes away", target: []domain.Namespace{stableRow}, wantErr: apperrors.ErrInvalidManifest},
		{name: "the arrow without a version", target: []domain.Namespace{"github.com/u/r"}, wantErr: apperrors.ErrInvalidManifest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			declared := map[domain.Namespace][]domain.Namespace{stableRow: tt.current, nightlyRow: tt.target}

			added, retired, err := NewTargetDeps(&mocks.MockArrow{}, &mocks.MockRuntime{}, graphOf(declared), withdrawNothing).Compare(
				tt.pending,
				&domain.Arrow{Namespace: stableRow},
				&domain.Arrow{Namespace: nightlyRow},
			)

			require.ErrorIs(t, err, tt.wantErr)
			assert.ElementsMatch(t, tt.added, added)
			assert.ElementsMatch(t, tt.retired, retired)
		})
	}
}

func graphOf(
	declared map[domain.Namespace][]domain.Namespace,
) *mocks.MockGraph {
	return &mocks.MockGraph{
		DeclaredFn: func(arrow *domain.Arrow) []domain.Namespace { return declared[arrow.Namespace] },
		DiffDepsFn: func(current, next *domain.Arrow) models.DepDiff {
			return models.DepDiff{Added: declared[next.Namespace], Removed: declared[current.Namespace]}
		},
	}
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
		kept        []domain.Namespace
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
			name:     "declared by the arrow that dropped it, whatever the edges say",
			given:    retiring{row: dependency, declared: []domain.Namespace{javaOld}, state: domain.ArrowStateReady},
			declared: javaOld,
		},
		{
			name:     "declared without a version",
			given:    retiring{row: dependency, declared: []domain.Namespace{java}, state: domain.ArrowStateReady},
			declared: javaOld,
		},
		{
			name:     "kept by the arrow that dropped it",
			given:    retiring{row: dependency, state: domain.ArrowStateReady},
			declared: javaOld,
			kept:     []domain.Namespace{javaOld},
		},
		{
			name:     "dropped without a version and kept with one",
			given:    retiring{row: dependency, versions: []domain.Namespace{javaOld}, state: domain.ArrowStateReady},
			declared: java,
			kept:     []domain.Namespace{javaOld},
		},
		{
			name:     "dropped with a version and kept without one",
			given:    retiring{row: dependency, state: domain.ArrowStateReady},
			declared: javaOld,
			kept:     []domain.Namespace{java},
		},
		{
			name:     "kept in another case",
			given:    retiring{row: dependency, state: domain.ArrowStateReady},
			declared: javaOld,
			kept:     []domain.Namespace{java.WithRef(strings.ToUpper(javaOld.Ref()))},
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
			left, err := tt.given.targetDeps().Retire(context.Background(), stableRow, []domain.Namespace{tt.declared}, tt.kept)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantErr != nil, slices.Contains(left, tt.declared))
			assert.Equal(t, tt.uninstalled, tt.given.uninstalled)
			assert.Equal(t, tt.stopped, tt.given.stopped)
		})
	}
}

func TestTargetDeps_Retire_OwnerWithoutARow(
	t *testing.T,
) {
	broken := errors.New("disk full")
	tests := []struct {
		name        string
		ownerErr    error
		left        []domain.Namespace
		uninstalled []domain.Namespace
	}{
		{name: "it is gone", ownerErr: apperrors.ErrNotFound, left: []domain.Namespace{}, uninstalled: []domain.Namespace{javaOld}},
		{name: "it can't be read", ownerErr: broken, left: []domain.Namespace{javaOld}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			given := retiring{row: &domain.Arrow{}, state: domain.ArrowStateReady}
			arrow := given.arrow()
			arrow.GetFn = missingRow(stableRow, tt.ownerErr)

			left, err := NewTargetDeps(arrow, given.runtime(), given.graph(), withdrawNothing).Retire(
				context.Background(), stableRow, []domain.Namespace{javaOld}, nil,
			)

			assert.Equal(t, len(tt.left) > 0, errors.Is(err, broken))
			assert.Equal(t, tt.left, left)
			assert.Equal(t, tt.uninstalled, given.uninstalled)
		})
	}
}

func missingRow(
	missing domain.Namespace,
	failure error,
) func(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		if ns == missing {
			return nil, failure
		}
		return &domain.Arrow{Namespace: ns}, nil
	}
}

func (r *retiring) targetDeps() TargetDeps {
	return NewTargetDeps(r.arrow(), r.runtime(), r.graph(), withdrawNothing)
}

func TestTargetDeps_Retire_OneFailureHoldsNoOtherUp(
	t *testing.T,
) {
	broken := errors.New("busy")
	given := retiring{row: &domain.Arrow{}, state: domain.ArrowStateReady}
	arrow := given.arrow()
	arrow.ResolveCataloguedFn = func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
		if ns == javaOld {
			return "", broken
		}
		return ns, nil
	}

	left, err := NewTargetDeps(arrow, given.runtime(), given.graph(), withdrawNothing).Retire(
		context.Background(), stableRow, []domain.Namespace{javaOld, redis}, nil,
	)

	require.ErrorIs(t, err, broken)
	assert.Equal(t, []domain.Namespace{javaOld}, left)
	assert.Equal(t, []domain.Namespace{redis}, given.uninstalled)
}
