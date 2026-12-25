package installation

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

func TestInstallSynced_WhatItBringsIsMarkedBeforeItIsInstalled(
	t *testing.T,
) {
	testCases := map[string]struct {
		markErr   error
		want      error
		installed []domain.Namespace
	}{
		"it can be marked":   {nil, nil, []domain.Namespace{knownDep}},
		"it can't be marked": {assert.AnError, assert.AnError, nil},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			l, look, installed := newLibrary(), &heldLook{markErr: tc.markErr}, []domain.Namespace(nil)
			l.graph.ResolveFn = nil
			l.runtime.BeginInstallFn = func(
				_ context.Context,
				order domainRuntime.RunOrder,
			) error {
				assert.Equal(t, []domain.Namespace{order.Namespace}, look.brought)
				installed = append(installed, order.Namespace)
				return nil
			}
			l.runtime.ListenEndedFn = installedFor(installJob())

			err := newFamilyUC(l.arrow, l.runtime, l.graph, &placements{}, look).InstallSynced(t.Context(), installJob(), []domain.Namespace{knownDep})

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, []domain.Namespace{knownDep}, look.brought)
			assert.Equal(t, tc.installed, installed)
		})
	}
}

func installedFor(
	job downloadjob.Job,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	return func(
		context.Context,
		domain.Namespace,
	) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		ended := make(chan domainRuntime.ArrowRuntime, 1)
		ended <- domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{
			JobID: job.ID, Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess,
		}}
		return ended, func() {}, nil
	}
}
