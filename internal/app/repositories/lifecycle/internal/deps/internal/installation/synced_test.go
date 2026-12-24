package installation

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func TestInstallSynced(
	t *testing.T,
) {
	tests := []struct {
		name      string
		given     adding
		added     []domain.Namespace
		installed []domain.Namespace
		want      error
	}{
		{name: "nothing is new", given: adding{resolveErr: assert.AnError}},
		{
			name:      "each after its own",
			given:     adding{plans: map[domain.Namespace]models.Plan{javaNew: planOf(redis)}},
			added:     []domain.Namespace{javaNew},
			installed: []domain.Namespace{redis, javaNew},
		},
		{name: "the arrow itself", added: []domain.Namespace{stableRow}, want: apperrors.ErrInvalidManifest},
		{
			name:  "a circle",
			given: adding{resolveErr: deptree.ErrCyclicDependency},
			added: []domain.Namespace{javaNew}, want: apperrors.ErrInvalidManifest,
		},
		{name: "its own can't be told", given: adding{resolveErr: assert.AnError}, added: []domain.Namespace{javaNew}, want: assert.AnError},
		{
			name:  "it can't be installed",
			given: adding{beginErr: assert.AnError}, added: []domain.Namespace{javaNew},
			installed: []domain.Namespace{javaNew}, want: apperrors.ErrDependencyFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := downloadjob.Job{ID: "a", Namespace: stableRow}

			err := tt.given.installation().InstallSynced(t.Context(), job, tt.added)

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.installed, tt.given.installed)
		})
	}
}

func TestInstallSynced_OneThatIsInstalled_IsLeftAsItIs(
	t *testing.T,
) {
	l := newLibrary()

	assert.NoError(t, l.installation().InstallSynced(t.Context(), installJob(), []domain.Namespace{readyDep}))
}

func TestInstallSynced_ItsStateCannotBeRead(
	t *testing.T,
) {
	l := newLibrary()
	l.runtime.GetStateFn = failingFor(knownDep)

	assert.ErrorIs(t, l.installation().InstallSynced(t.Context(), installJob(), []domain.Namespace{knownDep}), assert.AnError)
}
