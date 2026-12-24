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
	used      = domain.Namespace("github.com/u/game@release")
	neverUsed = domain.Namespace("github.com/u/game@release/1")
	shop      = domain.Namespace("github.com/u/shop@stable")
)

type keptFolders struct {
	rows []domain.Namespace
	err  error
}

func (k *keptFolders) KeepFolders(
	_ context.Context,
	rows []domain.Namespace,
) error {
	k.rows = rows
	return k.err
}

func catalogOf(
	err error,
) *ucmocks.MockArrow {
	views := []models.ArrowView{
		{Versions: []models.VersionView{{Namespace: used}, {Namespace: neverUsed}}},
		{Versions: []models.VersionView{{Namespace: shop}}},
	}
	return &ucmocks.MockArrow{
		ListFn: func(context.Context, *bool) ([]models.ArrowView, error) { return views, err },
	}
}

func runsOf(
	err error,
) *ucmocks.MockRuntime {
	return &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			if ns == neverUsed {
				return nil, nil
			}
			return &domainRuntime.ArrowRuntime{}, err
		},
	}
}

func TestKeepFolder(
	t *testing.T,
) {
	full := errors.New("disk full")
	tests := []struct {
		name    string
		listErr error
		runErr  error
		keepErr error
		want    []domain.Namespace
		wantErr error
	}{
		{name: "every version that ever ran", want: []domain.Namespace{used, shop}},
		{name: "a catalog that can't be read", listErr: full, wantErr: full},
		{name: "a run that can't be read", runErr: full, wantErr: full},
		{name: "a list that can't be written", keepErr: full, want: []domain.Namespace{used, shop}, wantErr: full},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folders := &keptFolders{err: tt.keepErr}

			err := keepfolder.KeepFolder(context.Background(), catalogOf(tt.listErr), runsOf(tt.runErr), folders)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, folders.rows)
		})
	}
}
