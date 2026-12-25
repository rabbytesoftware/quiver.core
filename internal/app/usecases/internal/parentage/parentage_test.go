package parentage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/parentage"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	serverRow = domain.Namespace("github.com/acme/server@stable")
	mapsRow   = domain.Namespace("github.com/acme/maps@stable")
)

func linkedTo(
	linkErr error,
) parentage.Parentage {
	graph := &mocks.MockGraph{}
	graph.ParentOfFn = func(_ context.Context, ns domain.Namespace) (domain.Namespace, bool, error) {
		if ns == mapsRow {
			return serverRow, true, linkErr
		}
		return "", false, linkErr
	}
	return parentage.New(graph)
}

func mapsIn(
	state domain.ArrowState,
	parent domain.Namespace,
) models.ArrowListDTO {
	return models.ArrowListDTO{
		Namespace: mapsRow.BareNamespace(),
		Versions:  []models.InstalledVersionDTO{{Ref: "v1", State: state}, {Ref: "stable", State: state}},
		Parent:    parent,
	}
}

func TestParentage_OnlyAnInstalledExtensionHasAParent(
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
			arrows, err := linkedTo(nil).WithParents(t.Context(), []models.ArrowListDTO{mapsIn(state, "")})
			require.NoError(t, err)
			parent, err := linkedTo(nil).ParentOf(t.Context(), mapsRow, state)
			require.NoError(t, err)

			assert.Equal(t, []models.ArrowListDTO{mapsIn(state, want)}, arrows)
			assert.Equal(t, want, parent)
		})
	}
}

func TestParentage_ALinkThatCannotBeReadIsAnError(
	t *testing.T,
) {
	unreadable := linkedTo(assert.AnError)

	_, listErr := unreadable.WithParents(t.Context(), []models.ArrowListDTO{mapsIn(domain.ArrowStateReady, "")})
	_, detailErr := unreadable.ParentOf(t.Context(), mapsRow, domain.ArrowStateReady)

	assert.ErrorIs(t, listErr, assert.AnError)
	assert.ErrorIs(t, detailErr, assert.AnError)
}
