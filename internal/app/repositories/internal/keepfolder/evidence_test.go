package keepfolder_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/keepfolder"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func runtimeIs(
	rt domainRuntime.ArrowRuntime,
) *ucmocks.MockRuntime {
	return &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			if ns != rt.Ref {
				return nil, nil
			}
			return &rt, nil
		},
	}
}

func TestKeepFolder_JudgesWhichVersionsWereUsed(
	t *testing.T,
) {
	now := time.Now()
	full := errors.New("disk full")
	tests := []struct {
		name    string
		version models.VersionView
		runs    *ucmocks.MockRuntime
		used    []domain.Namespace
		unknown []domain.Namespace
	}{
		{name: "only in the catalog", version: models.VersionView{Namespace: insideOne}, runs: runsOf(nil)},
		{name: "whose first install was interrupted", version: models.VersionView{Namespace: insideOne}, runs: runsOf(nil, insideOne), used: []domain.Namespace{insideOne}},
		{
			name:    "found installed on this machine, and never run",
			version: models.VersionView{Namespace: insideOne, Metadata: domain.Arrow{InstalledAt: now}},
			runs:    runtimeIs(domainRuntime.ArrowRuntime{Ref: insideOne, State: domain.ArrowStateReady}),
		},
		{
			name:    "installed by its own steps",
			version: models.VersionView{Namespace: insideOne, Metadata: domain.Arrow{InstalledAt: now}},
			runs: runtimeIs(domainRuntime.ArrowRuntime{
				Ref:        insideOne,
				State:      domain.ArrowStateReady,
				LastReturn: &domainRuntime.Return{Method: domain.MethodInstall},
			}),
			used: []domain.Namespace{insideOne},
		},
		{
			name:    "installed once, and reset",
			version: models.VersionView{Namespace: insideOne, Metadata: domain.Arrow{InstalledAt: now}},
			runs:    runsOf(nil),
			used:    []domain.Namespace{insideOne},
		},
		{
			name:    "used once",
			version: models.VersionView{Namespace: insideOne, Metadata: domain.Arrow{LastUsedAt: now}},
			runs:    runsOf(nil),
			used:    []domain.Namespace{insideOne},
		},
		{
			name:    "added by the person",
			version: models.VersionView{Namespace: shop, Metadata: domain.Arrow{UserInstalled: true}},
			runs:    runsOf(nil),
			used:    []domain.Namespace{shop},
		},
		{
			name:    "added by the person, with a name inside another arrow's",
			version: models.VersionView{Namespace: insideOne, Metadata: domain.Arrow{UserInstalled: true}},
			runs:    runsOf(nil),
		},
		{
			name:    "a runtime that can't be read",
			version: models.VersionView{Namespace: insideOne},
			runs:    runsOf(map[domain.Namespace]error{insideOne: full}),
			unknown: []domain.Namespace{insideOne},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folders := &askedFolders{}
			catalog := catalogOf(nil, models.VersionView{Namespace: game}, tt.version)

			err := keepfolder.KeepFolder(context.Background(), catalog, tt.runs, folders)

			require.NoError(t, err)
			assert.Equal(t, &askedFolders{
				used:    tt.used,
				unknown: tt.unknown,
				catalog: []domain.Namespace{game, tt.version.Namespace},
			}, folders)
		})
	}
}
