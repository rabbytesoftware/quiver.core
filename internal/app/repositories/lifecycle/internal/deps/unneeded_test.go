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
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type retiring struct {
	row         *domain.Arrow
	rowErr      error
	nameErr     error
	versions    []domain.Namespace
	versionsErr error
	needed      map[domain.Namespace][]domain.Namespace
	neededErr   error
	declared    []domain.Namespace
	keeper      *domainRuntime.ArrowRuntime
	keeperErr   error
	catalogErr  error
	state       domain.ArrowState
	stateErr    error
	beginErr    error
	uninstalled []domain.Namespace
	stopped     []domain.Namespace
}

func (r *retiring) arrow() *mocks.MockArrow {
	return &mocks.MockArrow{
		ListFn: func(context.Context, *bool) ([]models.ArrowView, error) {
			view := models.ArrowView{Versions: []models.VersionView{{Namespace: nightlyRow}}}
			return []models.ArrowView{view}, r.catalogErr
		},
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
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			if ns == stableRow {
				return &domain.Arrow{Namespace: ns}, nil
			}
			return r.row, r.rowErr
		},
	}
}

func (r *retiring) runtime() *mocks.MockRuntime {
	return &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return r.state, r.stateErr },
		GetRuntimeFn: func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return r.keeper, r.keeperErr
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			r.uninstalled = append(r.uninstalled, ns)
			return r.beginErr
		},
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			r.stopped = append(r.stopped, ns)
			return r.beginErr
		},
	}
}

func (r *retiring) graph() *mocks.MockGraph {
	return &mocks.MockGraph{
		GetDependentsFn: func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
			return r.needed[ns], r.neededErr
		},
		DeclaredFn: func(*domain.Arrow) []domain.Namespace { return r.declared },
	}
}

func (r *retiring) cascadeBesides(
	owner domain.Namespace,
) *unneeded {
	return &unneeded{
		arrow:   r.arrow(),
		runtime: r.runtime(),
		keepers: &keepers{arrow: r.arrow(), runtime: r.runtime()},
		besides: owner,
		isNeeded: func(_ context.Context, row domain.Namespace) (bool, error) {
			return len(r.needed[row]) > 0, r.neededErr
		},
	}
}

func keeperOf(
	state domain.ArrowState,
	kept ...domain.Namespace,
) *domainRuntime.ArrowRuntime {
	return &domainRuntime.ArrowRuntime{State: state, PendingDepSync: &domainRuntime.DepSyncInfo{KeptDeps: kept}}
}

func TestUnneeded_Stop(
	t *testing.T,
) {
	broken := errors.New("disk full")
	tests := []struct {
		name    string
		given   retiring
		stopped []domain.Namespace
		wantErr error
	}{
		{name: "running", given: retiring{state: domain.ArrowStateRunning}, stopped: []domain.Namespace{redis}},
		{name: "not running", given: retiring{state: domain.ArrowStateReady}},
		{
			name: "needed",
			given: retiring{
				state:  domain.ArrowStateRunning,
				needed: map[domain.Namespace][]domain.Namespace{redis: {nightlyRow}},
			},
		},
		{
			name:  "kept for the files of another arrow",
			given: retiring{state: domain.ArrowStateRunning, keeper: keeperOf(domain.ArrowStateOutdated, redis)},
		},
		{name: "a state that can't be read", given: retiring{stateErr: broken}, wantErr: broken},
		{
			name:    "dependents that can't be read",
			given:   retiring{state: domain.ArrowStateRunning, neededErr: broken},
			wantErr: broken,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.given.cascadeBesides(stableRow).stop(context.Background(), redis)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.stopped, tt.given.stopped)
		})
	}
}

func TestUnneeded_Uninstall(
	t *testing.T,
) {
	broken := errors.New("disk full")
	dependency := &domain.Arrow{Namespace: redis}
	gone := []domain.Namespace{redis}
	tests := []struct {
		name        string
		given       retiring
		besides     domain.Namespace
		uninstalled []domain.Namespace
		wantErr     error
	}{
		{name: "nothing uses it", given: retiring{row: dependency}, uninstalled: gone},
		{name: "asked for by the person", given: retiring{row: &domain.Arrow{UserInstalled: true}}},
		{name: "no row", given: retiring{rowErr: apperrors.ErrNotFound}},
		{name: "an empty row"},
		{name: "a row that can't be read", given: retiring{rowErr: broken}, wantErr: broken},
		{
			name:  "needed",
			given: retiring{row: dependency, needed: map[domain.Namespace][]domain.Namespace{redis: {nightlyRow}}},
		},
		{
			name:  "kept for the files of another arrow",
			given: retiring{row: dependency, keeper: keeperOf(domain.ArrowStateOutdated, redis)},
		},
		{
			name:  "kept without a version",
			given: retiring{row: dependency, keeper: keeperOf(domain.ArrowStateReady, redis.BareNamespace())},
		},
		{
			name:        "another version is kept",
			given:       retiring{row: dependency, keeper: keeperOf(domain.ArrowStateReady, redis.WithRef("beta"))},
			uninstalled: gone,
		},
		{
			name:        "kept by the arrow that ended",
			given:       retiring{row: dependency, keeper: keeperOf(domain.ArrowStateReady, redis)},
			besides:     nightlyRow,
			uninstalled: gone,
		},
		{
			name:        "kept by an arrow whose files are gone",
			given:       retiring{row: dependency, keeper: keeperOf(domain.ArrowStateAbsent, redis)},
			uninstalled: gone,
		},
		{name: "a catalog that can't be read", given: retiring{row: dependency, catalogErr: broken}, wantErr: broken},
		{name: "a runtime that can't be read", given: retiring{row: dependency, keeperErr: broken}, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.given.cascadeBesides(tt.besides).uninstall(context.Background(), redis)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.uninstalled, tt.given.uninstalled)
		})
	}
}
