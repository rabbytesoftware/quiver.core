package keeping

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type needing struct {
	rows        []domain.Namespace
	runtimes    map[domain.Namespace]*domainRuntime.ArrowRuntime
	any         []domain.Namespace
	pinned      []domain.Namespace
	catalogErr  error
	versionsErr error
	stateErr    error
	neededErr   error
	begun       []domain.Namespace
}

func (n *needing) deps() Deps {
	arrow := &mocks.MockArrow{
		ListRowsFn: func(context.Context) ([]domain.Namespace, error) { return n.rows, n.catalogErr },
		ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
			versions := make([]domain.Arrow, len(n.rows))
			for i, row := range n.rows {
				versions[i] = domain.Arrow{Namespace: row}
			}
			return versions, n.versionsErr
		},
	}
	runtime := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return n.runtimes[ns], nil
		},
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if n.runtimes[ns] == nil {
				return domain.ArrowStateAbsent, n.stateErr
			}
			return n.runtimes[ns].State, n.stateErr
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			n.begun = append(n.begun, ns)
			return nil
		},
	}
	graph := &mocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return n.any, n.neededErr
		},
		GetVersionDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return n.pinned, n.neededErr
		},
	}
	return New(arrow, runtime, graph, nil, nil, nil, withdrawNothing, nil)
}

func inState(
	state domain.ArrowState,
) *domainRuntime.ArrowRuntime {
	return &domainRuntime.ArrowRuntime{State: state}
}

func TestDependents(
	t *testing.T,
) {
	broken := errors.New("disk full")
	java := javaOld.BareNamespace()
	both := []domain.Namespace{javaOld, javaNew, stableRow}
	loose := []domain.Namespace{nightlyRow}
	tests := []struct {
		name    string
		given   needing
		want    []domain.Namespace
		wantErr error
	}{
		{name: "nobody needs it", given: needing{rows: both}, want: []domain.Namespace{}},
		{
			name:  "the last version, needed without a version",
			given: needing{rows: both, any: loose},
			want:  loose,
		},
		{
			name: "another version serves who needs any",
			given: needing{
				rows:     both,
				any:      loose,
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{javaNew: inState(domain.ArrowStateReady)},
			},
			want: []domain.Namespace{},
		},
		{
			name: "another version doesn't serve who needs this one",
			given: needing{
				rows:     both,
				any:      []domain.Namespace{nightlyRow, stableRow},
				pinned:   []domain.Namespace{stableRow},
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{javaNew: inState(domain.ArrowStateReady)},
			},
			want: []domain.Namespace{stableRow},
		},
		{
			name: "another version that isn't installed yet",
			given: needing{
				rows:     both,
				any:      loose,
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{javaNew: inState(domain.ArrowStateInstalling)},
			},
			want: loose,
		},
		{
			name: "another version that is leaving",
			given: needing{
				rows:     both,
				any:      loose,
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{javaNew: inState(domain.ArrowStateUninstalling)},
			},
			want: loose,
		},
		{
			name: "another arrow of the same repository",
			given: needing{
				rows: []domain.Namespace{javaOld, "github.com/u/java/tools@v21"},
				any:  loose,
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{
					"github.com/u/java/tools@v21": inState(domain.ArrowStateReady),
				},
			},
			want: loose,
		},
		{
			name: "kept for the files of another arrow",
			given: needing{
				rows:     both,
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{stableRow: keeperOf(domain.ArrowStateReady, javaOld)},
			},
			want: []domain.Namespace{stableRow},
		},
		{
			name: "kept without a version, and the last one",
			given: needing{
				rows:     both,
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{stableRow: keeperOf(domain.ArrowStateReady, java)},
			},
			want: []domain.Namespace{stableRow},
		},
		{
			name: "kept without a version, and another serves",
			given: needing{
				rows: both,
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{
					javaNew:   inState(domain.ArrowStateReady),
					stableRow: keeperOf(domain.ArrowStateReady, java),
				},
			},
			want: []domain.Namespace{},
		},
		{
			name: "kept by itself",
			given: needing{
				rows:     both,
				runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{javaOld: keeperOf(domain.ArrowStateReady, java)},
			},
			want: []domain.Namespace{},
		},
		{name: "versions that can't be read", given: needing{versionsErr: broken}, wantErr: broken},
		{name: "a state that can't be read", given: needing{rows: both, stateErr: broken}, wantErr: broken},
		{name: "dependents that can't be read", given: needing{neededErr: broken}, wantErr: broken},
		{name: "a catalog that can't be read", given: needing{catalogErr: broken}, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.given.deps().Dependents(context.Background(), javaOld)

			require.ErrorIs(t, err, tt.wantErr)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestUninstall_KeptForTheFilesOfAnotherArrow_IsRefused(
	t *testing.T,
) {
	given := needing{
		rows:     []domain.Namespace{javaOld, stableRow},
		runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{stableRow: keeperOf(domain.ArrowStateReady, javaOld)},
	}

	err := given.deps().Uninstall(context.Background(), javaOld, nil)

	require.ErrorIs(t, err, apperrors.ErrDependentsExist)
	var affected *apperrors.AffectedArrowsError
	require.ErrorAs(t, err, &affected)
	assert.Equal(t, map[string]any{"namespaces": []string{stableRow.String()}}, affected.Detail())
	assert.Empty(t, given.begun)
}

func TestVersionDependents_OnlyThoseThatNameIt(
	t *testing.T,
) {
	kept := &domainRuntime.ArrowRuntime{
		State:          domain.ArrowStateReady,
		PendingDepSync: &domainRuntime.DepSyncInfo{KeptDeps: []domain.Namespace{javaOld}},
	}
	given := needing{
		rows:     []domain.Namespace{javaOld, nightlyRow, stableRow, redis},
		any:      []domain.Namespace{nightlyRow, stableRow},
		pinned:   []domain.Namespace{stableRow},
		runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{redis: kept},
	}

	got, err := given.deps().VersionDependents(t.Context(), javaOld)

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{stableRow, redis}, got)

	given.neededErr = errors.New("disk full")
	_, err = given.deps().VersionDependents(t.Context(), javaOld)
	assert.ErrorIs(t, err, given.neededErr)
}
