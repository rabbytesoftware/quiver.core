package advance_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func listing(
	err error,
	names ...domain.Namespace,
) func(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	return func(
		context.Context,
		domain.Namespace,
	) ([]domain.Arrow, error) {
		rows := make([]domain.Arrow, len(names))
		for i, name := range names {
			rows[i] = domain.Arrow{Namespace: name}
		}
		return rows, err
	}
}

func TestReleaseName_OnlyWhatWasSwitchedFromItForgets(
	t *testing.T,
) {
	const stable, beta, gone = domain.Namespace("github.com/u/app@stable"), domain.Namespace("github.com/u/app@beta"), domain.Namespace("github.com/u/app@gone")
	rows := newTestAsynxArrow(t)
	for to, from := range map[domain.Namespace]domain.Namespace{nightlyApp: stable, beta: nightlyApp} {
		_, err := rows.SendWait(t.Context(), arrowcmds.Retarget{Previous: domain.Arrow{Namespace: from}, Next: domain.Arrow{Namespace: to}})
		require.NoError(t, err)
	}

	require.NoError(t, newTestable(&arrowStoreMocks.MockCQRS{ListRepositoryFn: listing(nil, nightlyApp, beta, gone)}, rows, nil, nil).ReleaseName(t.Context(), stable))
	unreadable := newTestable(&arrowStoreMocks.MockCQRS{ListRepositoryFn: listing(assert.AnError)}, rows, nil, nil).ReleaseName(t.Context(), stable)

	require.ErrorIs(t, unreadable, assert.AnError)
	left := map[domain.Namespace]domain.Namespace{}
	for _, ns := range []domain.Namespace{nightlyApp, beta} {
		row, err := rows.Get(t.Context(), ns.String())
		require.NoError(t, err)
		left[ns] = row.SwitchedFrom
	}
	assert.Equal(t, map[domain.Namespace]domain.Namespace{nightlyApp: "", beta: nightlyApp}, left)
}

func TestANameThatCannotBeReleased_GetsNoRow(
	t *testing.T,
) {
	store := storeWithNightly(nil, nil)
	store.ListRepositoryFn = listing(assert.AnError)
	rows := newTestAsynxArrow(t)
	cat := newTestable(store, rows, &mocks.Vault{}, &mocks.Manifold{ParseArrowFn: func(
		[]byte,
	) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: nightlyApp}, nil
	}})

	_, addErr := cat.AddDependency(t.Context(), nightlyApp)
	adoptErr := cat.AdoptInstalled(t.Context(), nightlyApp, "nightly")

	require.ErrorIs(t, addErr, assert.AnError)
	require.ErrorIs(t, adoptErr, assert.AnError)
	_, err := rows.Get(t.Context(), nightlyApp.String())
	assert.ErrorIs(t, err, asynxModels.ErrNotFound)
}

type unreadableRows struct {
	asynx.Asynx[domain.Arrow]
}

func (unreadableRows) Get(
	context.Context,
	string,
) (domain.Arrow, error) {
	return domain.Arrow{}, assert.AnError
}

func TestReleaseName_ARowThatCannotBeRead_IsAFailure(
	t *testing.T,
) {
	err := newTestable(&arrowStoreMocks.MockCQRS{ListRepositoryFn: listing(nil, nightlyApp)}, unreadableRows{}, nil, nil).ReleaseName(t.Context(), "github.com/u/app@stable")

	assert.ErrorIs(t, err, assert.AnError)
}

func TestAddDependency_ARowThatIsListedAlready_EndsTheSwitchAwayFromIt(
	t *testing.T,
) {
	const beta = domain.Namespace("github.com/u/app@beta")
	rows := newTestAsynxArrow(t)
	for _, cmd := range []asynxModels.Command[domain.Arrow]{
		arrowcmds.AddArrow{Namespace: nightlyApp},
		arrowcmds.Retarget{Previous: domain.Arrow{Namespace: nightlyApp}, Next: domain.Arrow{Namespace: beta}},
	} {
		_, err := rows.SendWait(t.Context(), cmd)
		require.NoError(t, err)
	}
	store := storeWithNightly(nil, nil)
	store.ListRepositoryFn = listing(nil, nightlyApp, beta)

	_, err := newTestable(store, rows, &mocks.Vault{}, &mocks.Manifold{}).AddDependency(t.Context(), nightlyApp)

	require.NoError(t, err)
	row, err := rows.Get(t.Context(), beta.String())
	require.NoError(t, err)
	assert.Empty(t, row.SwitchedFrom)
}

func TestAdopt_ARowThatIsListedAlready_EndsTheSwitchAwayFromIt(
	t *testing.T,
) {
	const stable = domain.Namespace("github.com/u/app@stable")
	resolved := domain.Resolved{Ref: "stable", Commit: "c1"}
	rows := newTestAsynxArrow(t)
	_, err := rows.SendWait(t.Context(), arrowcmds.AddArrow{Namespace: stable, Resolved: resolved})
	require.NoError(t, err)
	_, err = rows.SendWait(t.Context(), arrowcmds.Retarget{Previous: domain.Arrow{Namespace: stable}, Next: domain.Arrow{Namespace: nightlyApp}})
	require.NoError(t, err)
	store := &arrowStoreMocks.MockCQRS{ListRepositoryFn: listing(nil, stable, nightlyApp)}
	m := &mocks.Manifold{ParseArrowFn: func([]byte) (*domain.Arrow, error) { return &domain.Arrow{}, nil }}

	err = newTestable(store, rows, &mocks.Vault{}, m).Adopt(t.Context(), stable, domain.SelectorChannel, resolved, []byte("m"), "ARROW.md")

	require.NoError(t, err)
	switched, err := rows.Get(t.Context(), nightlyApp.String())
	require.NoError(t, err)
	assert.Empty(t, switched.SwitchedFrom)
}

func TestAdopt_ItsNameCannotBeReleased_ChangesNothing(
	t *testing.T,
) {
	store := &arrowStoreMocks.MockCQRS{ListRepositoryFn: listing(assert.AnError)}
	m := &mocks.Manifold{ParseArrowFn: func([]byte) (*domain.Arrow, error) { return &domain.Arrow{}, nil }}
	rows := newTestAsynxArrow(t)

	err := newTestable(store, rows, &mocks.Vault{}, m).Adopt(t.Context(), nightlyApp, domain.SelectorChannel, domain.Resolved{Ref: "nightly"}, []byte("m"), "ARROW.md")

	require.ErrorIs(t, err, assert.AnError)
	exists, err := rows.Exists(t.Context(), nightlyApp.String())
	require.NoError(t, err)
	assert.False(t, exists)
}
