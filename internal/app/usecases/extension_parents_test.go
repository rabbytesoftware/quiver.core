package usecases

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func linkedLibrary(
	state domain.ArrowState,
	linkErr error,
) ArrowUsecase {
	arrow := &ucmocks.MockArrow{
		ListFn: func(context.Context, *bool) ([]models.ArrowView, error) {
			older := domain.Namespace("github.com/acme/maps@v1")
			return []models.ArrowView{{
				Namespace: mapsRow.BareNamespace(),
				Versions:  []models.VersionView{{Namespace: older}, {Namespace: mapsRow}},
			}}, nil
		},
		GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
			return &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: mapsRow}}, nil
		},
	}
	runtime := &ucmocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return state, nil },
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: ns, State: state}, nil
		},
	}
	graph := &ucmocks.MockGraph{}
	graph.ParentOfFn = func(_ context.Context, ns domain.Namespace) (domain.Namespace, bool, error) {
		if ns == mapsRow {
			return serverRow, true, linkErr
		}
		return "", false, linkErr
	}
	return newArrowUC(arrow, graph, runtime)
}

func TestExtensionParents_OnlyAnInstalledExtensionHasOne(
	t *testing.T,
) {
	testCases := map[domain.ArrowState]domain.Namespace{
		domain.ArrowStateReady:      serverRow,
		domain.ArrowStateRunning:    serverRow,
		domain.ArrowStateAbsent:     "",
		domain.ArrowStateInstalling: "",
	}
	for state, want := range testCases {
		t.Run(string(state), func(t *testing.T) {
			library := linkedLibrary(state, nil)

			arrows, err := library.List(t.Context(), nil)
			require.NoError(t, err)
			detail, err := library.GetDetail(t.Context(), mapsRow)
			require.NoError(t, err)

			require.Len(t, arrows, 1)
			assert.Equal(t, want, arrows[0].Parent)
			assert.Equal(t, want, detail.Parent)
		})
	}
}

func TestExtensionParents_ALinkThatCannotBeReadIsAnError(
	t *testing.T,
) {
	library := linkedLibrary(domain.ArrowStateReady, assert.AnError)

	_, listErr := library.List(t.Context(), nil)
	_, detailErr := library.GetDetail(t.Context(), mapsRow)

	assert.ErrorIs(t, listErr, assert.AnError)
	assert.ErrorIs(t, detailErr, assert.AnError)
}
