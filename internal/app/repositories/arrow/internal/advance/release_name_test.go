package advance_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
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

	require.NoError(t, advance.ReleaseName(t.Context(), listing(nil, nightlyApp, beta, gone), rows, stable))
	unreadable := advance.ReleaseName(t.Context(), listing(assert.AnError), rows, stable)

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
	err := advance.ReleaseName(t.Context(), listing(nil, nightlyApp), unreadableRows{}, "github.com/u/app@stable")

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
