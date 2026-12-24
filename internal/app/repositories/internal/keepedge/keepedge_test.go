package keepedge_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/keepedge"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	gameStable  = domain.Namespace("github.com/u/game@stable")
	gameNightly = domain.Namespace("github.com/u/game@nightly")
	shop        = domain.Namespace("github.com/u/shop@stable")
)

func catalogOf(
	err error,
	arrows ...[]domain.Namespace,
) *ucmocks.MockArrow {
	views := make([]models.ArrowView, 0, len(arrows))
	for _, versions := range arrows {
		view := models.ArrowView{Namespace: versions[0].BareNamespace()}
		for _, ns := range versions {
			view.Versions = append(view.Versions, models.VersionView{
				Namespace: ns,
				Metadata:  domain.Arrow{Namespace: ns},
			})
		}
		views = append(views, view)
	}
	return &ucmocks.MockArrow{
		ListFn: func(context.Context, *bool) ([]models.ArrowView, error) { return views, err },
	}
}

func TestKeepEdges(
	t *testing.T,
) {
	full := errors.New("disk full")
	tests := []struct {
		name    string
		listErr error
		failing domain.Namespace
		want    []domain.Namespace
		wantErr error
	}{
		{name: "every version of every arrow", want: []domain.Namespace{gameStable, gameNightly, shop}},
		{name: "one that fails keeps none of the others back", failing: gameStable, want: []domain.Namespace{gameNightly, shop}, wantErr: full},
		{name: "a catalog that can't be read", listErr: full, wantErr: full},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kept := map[domain.Namespace]domain.Namespace{}
			edges := &ucmocks.MockGraph{
				SyncDependenciesFn: func(_ context.Context, ns domain.Namespace, arrow *domain.Arrow) error {
					if ns == tt.failing {
						return full
					}
					kept[ns] = arrow.Namespace
					return nil
				},
			}

			err := keepedge.KeepEdges(
				context.Background(),
				catalogOf(tt.listErr, []domain.Namespace{gameStable, gameNightly}, []domain.Namespace{shop}),
				edges,
			)

			require.ErrorIs(t, err, tt.wantErr)
			want := map[domain.Namespace]domain.Namespace{}
			for _, ns := range tt.want {
				want[ns] = ns
			}
			assert.Equal(t, want, kept)
		})
	}
}
