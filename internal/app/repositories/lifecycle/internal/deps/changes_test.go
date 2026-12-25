package deps

import (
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

func TestCompare(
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
				AddedDeps: []domain.Namespace{javaNew}, RemovedDeps: []domain.Namespace{javaOld}, KeptDeps: []domain.Namespace{redis, javaNew},
			},
			target:  []domain.Namespace{javaNew},
			added:   []domain.Namespace{javaNew},
			retired: []domain.Namespace{javaOld, redis},
		},
		{
			name:    "a name without a version that the same row answers to",
			current: []domain.Namespace{javaOld},
			target:  []domain.Namespace{javaOld.BareNamespace()},
			added:   []domain.Namespace{javaOld.BareNamespace()},
		},
		{name: "the new version itself", target: []domain.Namespace{nightlyRow}, wantErr: apperrors.ErrInvalidManifest},
		{name: "the version that goes away", target: []domain.Namespace{stableRow}, wantErr: apperrors.ErrInvalidManifest},
		{name: "the arrow without a version", target: []domain.Namespace{"github.com/u/r"}, wantErr: apperrors.ErrInvalidManifest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			declared := map[domain.Namespace][]domain.Namespace{stableRow: tt.current, nightlyRow: tt.target}

			added, retired, err := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, graphOf(declared)).deps.Compare(
				t.Context(),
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
