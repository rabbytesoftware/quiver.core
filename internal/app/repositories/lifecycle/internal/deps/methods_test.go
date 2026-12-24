package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
)

func opening(
	ns domain.Namespace,
	ports ...string,
) consent.Permission {
	return consent.Permission{Type: consent.PermissionTypeInternet, Arrow: ns.String(), Ports: ports}
}

func methodsWorld(
	named names,
) *servicesWorld {
	w := newServicesWorld(named)
	w.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns}, nil
	}
	w.runtime.MethodsFn = func(arrow domain.Arrow) []domain.MethodEntry {
		return []domain.MethodEntry{
			{Name: domain.MethodInstall},
			{Name: domain.MethodExecute, Consent: consent.For([]consent.Permission{opening(arrow.Namespace, "PORT")})},
			{Name: "backup"},
		}
	}
	return w
}

func toStart(
	permissions ...consent.Permission,
) []domain.MethodEntry {
	return []domain.MethodEntry{
		{Name: domain.MethodInstall},
		{Name: domain.MethodExecute, Consent: consent.For(permissions)},
		{Name: "backup"},
	}
}

func TestMethods_ExecuteNamesItsServicesPorts(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		named names
		state domain.ArrowState
		want  []domain.MethodEntry
	}{
		{name: "no services", state: domain.ArrowStateReady, want: toStart(opening(shop, "PORT"))},
		{name: "ready", named: names{shop: {database.BareNamespace()}, database: {disk}}, state: domain.ArrowStateReady, want: toStart(opening(shop, "PORT"), opening(disk, "PORT"), opening(database, "PORT"))},
		{name: "running", named: names{shop: {database}}, state: domain.ArrowStateRunning, want: toStart(opening(shop, "PORT"), opening(database, "PORT"))},
		{name: "not installed", named: names{shop: {database}}, state: domain.ArrowStateAbsent, want: toStart(opening(shop, "PORT"))},
		{name: "a service is missing", named: names{shop: {"github.com/acme/gone"}}, state: domain.ArrowStateReady, want: toStart(opening(shop, "PORT"))},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := methodsWorld(tc.named)
			w.set(shop, tc.state, nil)

			got, err := w.Methods(t.Context(), domain.Arrow{Namespace: shop})

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestMethods_NothingToStart(
	t *testing.T,
) {
	w := methodsWorld(names{shop: {database}})
	custom := []domain.MethodEntry{{Name: "backup"}}
	w.runtime.MethodsFn = func(domain.Arrow) []domain.MethodEntry { return custom }

	got, err := w.Methods(t.Context(), domain.Arrow{Namespace: shop})

	require.NoError(t, err)
	assert.Equal(t, custom, got)
}

func TestMethods_ServiceWithoutPorts(
	t *testing.T,
) {
	w := methodsWorld(names{shop: {database}})
	w.runtime.MethodsFn = func(arrow domain.Arrow) []domain.MethodEntry {
		if arrow.Namespace == database {
			return nil
		}
		return []domain.MethodEntry{{Name: domain.MethodExecute}}
	}

	got, err := w.Methods(t.Context(), domain.Arrow{Namespace: shop})

	require.NoError(t, err)
	assert.Equal(t, []domain.MethodEntry{{Name: domain.MethodExecute, Consent: consent.For(nil)}}, got)
}

func TestMethods_ServicesOutOfReach(
	t *testing.T,
) {
	w := methodsWorld(names{shop: {database}})
	w.graph.ServicesFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
		return nil, apperrors.ErrFetchFailed
	}

	got, err := w.Methods(t.Context(), domain.Arrow{Namespace: shop})

	require.NoError(t, err)
	assert.Equal(t, toStart(opening(shop, "PORT")), got)
}

func TestMethods_Unreadable(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		spoil func(w *servicesWorld)
		want  error
	}{
		{name: "the arrow's state", spoil: func(w *servicesWorld) {
			w.runtime.GetStateFn = func(context.Context, domain.Namespace) (domain.ArrowState, error) { return "", errRefused }
		}, want: errRefused},
		{name: "its services", spoil: func(w *servicesWorld) {
			w.graph.ServicesFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return nil, errRefused }
		}, want: errRefused},
		{name: "a service", spoil: func(w *servicesWorld) {
			w.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, apperrors.ErrFetchFailed }
		}, want: apperrors.ErrFetchFailed},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := methodsWorld(names{shop: {database}})
			tc.spoil(w)

			_, err := w.Methods(t.Context(), domain.Arrow{Namespace: shop})

			require.ErrorIs(t, err, tc.want)
		})
	}
}
