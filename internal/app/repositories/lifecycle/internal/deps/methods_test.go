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

const (
	shop     = domain.Namespace("github.com/acme/shop@stable")
	database = domain.Namespace("github.com/acme/database@v2")
	disk     = domain.Namespace("github.com/acme/disk@v1")
)

type names = map[domain.Namespace][]domain.Namespace

func opening(
	ns domain.Namespace,
	ports ...string,
) consent.Permission {
	return consent.Permission{Type: consent.PermissionTypeInternet, Arrow: ns.String(), Ports: ports}
}

type methodsWorld struct {
	*library
	named names
}

func newMethodsWorld(
	named names,
) *methodsWorld {
	w := &methodsWorld{library: newLibrary(), named: named}
	for _, ns := range []domain.Namespace{shop, database, disk} {
		w.states[ns] = domain.ArrowStateReady
	}
	w.graph.ServicesFn = func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) { return w.named[ns], nil }
	w.arrow.ResolveCataloguedFn = w.resolve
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

func (w *methodsWorld) resolve(
	_ context.Context,
	name domain.Namespace,
) (domain.Namespace, error) {
	for ns := range w.states {
		if ns == name || ns.BareNamespace() == name {
			return ns, nil
		}
	}
	return "", apperrors.ErrNotFound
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
			w := newMethodsWorld(tc.named)
			w.states[shop] = tc.state

			got, err := w.deps().Methods(t.Context(), domain.Arrow{Namespace: shop})

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestMethods_NothingToStart(
	t *testing.T,
) {
	w := newMethodsWorld(names{shop: {database}})
	custom := []domain.MethodEntry{{Name: "backup"}}
	w.runtime.MethodsFn = func(domain.Arrow) []domain.MethodEntry { return custom }

	got, err := w.deps().Methods(t.Context(), domain.Arrow{Namespace: shop})

	require.NoError(t, err)
	assert.Equal(t, custom, got)
}

func TestMethods_ServiceWithoutPorts(
	t *testing.T,
) {
	w := newMethodsWorld(names{shop: {database}})
	w.runtime.MethodsFn = func(arrow domain.Arrow) []domain.MethodEntry {
		if arrow.Namespace == database {
			return nil
		}
		return []domain.MethodEntry{{Name: domain.MethodExecute}}
	}

	got, err := w.deps().Methods(t.Context(), domain.Arrow{Namespace: shop})

	require.NoError(t, err)
	assert.Equal(t, []domain.MethodEntry{{Name: domain.MethodExecute, Consent: consent.For(nil)}}, got)
}

func TestMethods_UnreadableServicesLeaveTheArrowsOwnPorts(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		spoil func(w *methodsWorld)
	}{
		{name: "its services", spoil: func(w *methodsWorld) {
			w.graph.ServicesFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return nil, assert.AnError }
		}},
		{name: "a service", spoil: func(w *methodsWorld) {
			w.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := newMethodsWorld(names{shop: {database}})
			tc.spoil(w)

			got, err := w.deps().Methods(t.Context(), domain.Arrow{Namespace: shop})

			require.NoError(t, err)
			assert.Equal(t, toStart(opening(shop, "PORT")), got)
		})
	}
}

func TestMethods_TheArrowsOwnStateIsUnreadable(
	t *testing.T,
) {
	w := newMethodsWorld(names{shop: {database}})
	w.runtime.GetStateFn = func(context.Context, domain.Namespace) (domain.ArrowState, error) { return "", assert.AnError }

	_, err := w.deps().Methods(t.Context(), domain.Arrow{Namespace: shop})

	require.ErrorIs(t, err, assert.AnError)
}

func TestMethods_ARowNobodyCanDecode_StillListsWhatTheArrowCanDo(
	t *testing.T,
) {
	w := newMethodsWorld(names{shop: {database}})
	w.runtime.GetStateFn = func(context.Context, domain.Namespace) (domain.ArrowState, error) {
		return "", apperrors.NewAffectedArrows(apperrors.ErrStateUnreadable, []domain.Namespace{shop})
	}

	got, err := w.deps().Methods(t.Context(), domain.Arrow{Namespace: shop})

	require.NoError(t, err)
	assert.Equal(t, toStart(opening(shop, "PORT")), got)
}
