package keepfolder_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/keepfolder"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	game      = domain.Namespace("github.com/u/game@release")
	insideOne = domain.Namespace("github.com/u/game@Release/1")
	shop      = domain.Namespace("github.com/u/shop@feat/x")
)

type askedFolders struct {
	used      []domain.Namespace
	unknown   []domain.Namespace
	catalog   []domain.Namespace
	keepErr   error
	finishErr error
}

func (a *askedFolders) KeepFolders(
	_ context.Context,
	used []domain.Namespace,
	unknown []domain.Namespace,
) error {
	a.used, a.unknown = used, unknown
	return a.keepErr
}

func (a *askedFolders) FinishRemovals(
	_ context.Context,
	catalog []domain.Namespace,
) error {
	a.catalog = catalog
	return a.finishErr
}

func catalogOf(
	err error,
	versions ...models.VersionView,
) *ucmocks.MockArrow {
	views := make([]models.ArrowView, len(versions))
	rows := make([]domain.Namespace, len(versions))
	for i, version := range versions {
		views[i] = models.ArrowView{Versions: []models.VersionView{version}}
		rows[i] = version.Namespace
	}
	return &ucmocks.MockArrow{
		ListRowsFn: func(context.Context) ([]domain.Namespace, error) { return rows, nil },
		ListFn:     func(context.Context, *bool) ([]models.ArrowView, error) { return views, err },
	}
}

func runsOf(
	broken map[domain.Namespace]error,
	ran ...domain.Namespace,
) *ucmocks.MockRuntime {
	runtimes := map[domain.Namespace]*domainRuntime.ArrowRuntime{}
	for _, ns := range ran {
		runtimes[ns] = &domainRuntime.ArrowRuntime{Ref: ns}
	}
	return &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return runtimes[ns], broken[ns]
		},
	}
}

func TestKeepFolder_Failures(
	t *testing.T,
) {
	full := errors.New("disk full")
	rows := []domain.Namespace{game}
	tests := []struct {
		name        string
		listErr     error
		folders     askedFolders
		wantCatalog []domain.Namespace
	}{
		{name: "a catalog that can't be read", listErr: full},
		{name: "a list that can't be written", folders: askedFolders{keepErr: full}, wantCatalog: rows},
		{name: "a removal that fails", folders: askedFolders{finishErr: full}, wantCatalog: rows},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			catalog := catalogOf(tt.listErr, models.VersionView{Namespace: game})

			err := keepfolder.KeepFolder(context.Background(), catalog, runsOf(nil), &tt.folders)

			require.ErrorIs(t, err, full)
			assert.Equal(t, tt.wantCatalog, tt.folders.catalog)
		})
	}
}

func listing(
	rows []domain.Namespace,
	err error,
) func(
	ctx context.Context,
) ([]domain.Namespace, error) {
	return func(context.Context) ([]domain.Namespace, error) { return rows, err }
}

func TestKeepFolder_RowsThatCannotBeRead(
	t *testing.T,
) {
	full := errors.New("disk full")
	tests := []struct {
		name    string
		rows    []domain.Namespace
		rowsErr error
		want    askedFolders
	}{
		{
			name: "a row that can't be decoded may own its folder",
			rows: []domain.Namespace{game, insideOne},
			want: askedFolders{unknown: []domain.Namespace{insideOne}, catalog: []domain.Namespace{game, insideOne}},
		},
		{name: "names that can't be read", rowsErr: full},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folders := askedFolders{}
			catalog := catalogOf(nil, models.VersionView{Namespace: game})
			catalog.ListRowsFn = listing(tt.rows, tt.rowsErr)

			err := keepfolder.KeepFolder(context.Background(), catalog, runsOf(nil), &folders)

			require.ErrorIs(t, err, tt.rowsErr)
			assert.Equal(t, tt.want, folders)
		})
	}
}
