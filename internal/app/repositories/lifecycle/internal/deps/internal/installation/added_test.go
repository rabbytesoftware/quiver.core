package installation

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type adding struct {
	plans      map[domain.Namespace]models.Plan
	resolveErr error
	beginErr   error
	installed  []domain.Namespace
}

func (a *adding) installation() *installation {
	runtime := &mocks.MockRuntime{
		BeginInstallFn: func(_ context.Context, order domainRuntime.RunOrder) error {
			a.installed = append(a.installed, order.Namespace)
			return a.beginErr
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ended := make(chan domainRuntime.ArrowRuntime, 1)
			ended <- domainRuntime.ArrowRuntime{}
			return ended, func() {}, nil
		},
	}
	graph := &mocks.MockGraph{ResolveFn: func(_ context.Context, ns domain.Namespace) (models.Plan, error) {
		return a.plans[ns], a.resolveErr
	}}
	return newUC(&mocks.MockArrow{}, runtime, graph).installation
}

func planOf(
	ns domain.Namespace,
) models.Plan {
	return models.Plan{{Namespace: ns, Type: domain.ToolDep}}
}

func TestInstallAdded(
	t *testing.T,
) {
	tests := []struct {
		name      string
		given     adding
		installed []domain.Namespace
		want      error
	}{
		{name: "each after its own", given: adding{plans: map[domain.Namespace]models.Plan{javaNew: planOf(redis)}}, installed: []domain.Namespace{redis, javaNew}},
		{name: "one that needs the old version", given: adding{plans: map[domain.Namespace]models.Plan{javaNew: planOf(stableRow)}}, want: apperrors.ErrInvalidManifest},
		{name: "one that needs the new version", given: adding{plans: map[domain.Namespace]models.Plan{javaNew: planOf(nightlyRow)}}, want: apperrors.ErrInvalidManifest},
		{
			name:  "one that needs any version",
			given: adding{plans: map[domain.Namespace]models.Plan{javaNew: planOf(stableRow.BareNamespace())}},
			want:  apperrors.ErrInvalidManifest,
		},
		{name: "its own can't be told", given: adding{resolveErr: assert.AnError}, want: assert.AnError},
		{name: "it can't be installed", given: adding{beginErr: assert.AnError}, installed: []domain.Namespace{javaNew}, want: apperrors.ErrDependencyFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := downloadjob.Job{ID: "a", Namespace: stableRow, SwitchTo: nightlyRow}

			err := tt.given.installation().InstallAdded(t.Context(), job, []domain.Namespace{javaNew})

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.installed, tt.given.installed)
		})
	}
}

func TestInstallAdded_TheArrowItself(
	t *testing.T,
) {
	job := downloadjob.Job{Namespace: stableRow, SwitchTo: nightlyRow}

	err := (&adding{}).installation().InstallAdded(t.Context(), job, []domain.Namespace{stableRow})

	assert.ErrorIs(t, err, apperrors.ErrInvalidManifest)
}
