package arrow_test

import (
	"context"
	"errors"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMarkUserInstalled(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@v1.0.0")
	testCases := []struct {
		name string
		rows []arrowcmds.AddArrow
		err  error
	}{
		{name: "a dependency row becomes the user's", rows: []arrowcmds.AddArrow{{Namespace: ns}}},
		{name: "an already owned row is left alone", rows: []arrowcmds.AddArrow{{Namespace: ns, DirectInstall: true}}},
		{name: "an unknown arrow is an error", err: apperrors.ErrNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			axArrow := asynxHolding(t, tc.rows)
			cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)

			err := cat.MarkUserInstalled(context.Background(), ns)

			require.ErrorIs(t, err, tc.err)
			got, _ := axArrow.Get(context.Background(), ns.String())
			assert.Equal(t, tc.err == nil, got.UserInstalled)
		})
	}
}

func asynxHolding(
	t *testing.T,
	rows []arrowcmds.AddArrow,
) asynx.Asynx[domain.Arrow] {
	t.Helper()
	axArrow := newTestAsynxArrow(t)
	for _, row := range rows {
		_, err := axArrow.SendWait(context.Background(), row)
		require.NoError(t, err)
	}
	return axArrow
}

func TestMarkUserInstalled_WriteFails(
	t *testing.T,
) {
	broken := errors.New("event store down")
	testCases := []struct {
		name    string
		sendErr error
		wantErr error
	}{
		{name: "the row changed under it", sendErr: asynxModels.ErrPipelineFailed, wantErr: apperrors.ErrStateViolation},
		{name: "the row refused it", sendErr: asynxModels.ErrValidation, wantErr: apperrors.ErrStateViolation},
		{name: "the store is down", sendErr: broken, wantErr: broken},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, asynxRefusing(tc.sendErr), nil, nil)

			err := cat.MarkUserInstalled(context.Background(), testNs())

			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func asynxRefusing(
	err error,
) *arrowMocks.AsynxArrow {
	return &arrowMocks.AsynxArrow{
		GetFn: func(
			context.Context,
			string,
		) (domain.Arrow, error) {
			return domain.Arrow{}, nil
		},
		SendWaitFn: func(
			context.Context,
			asynxModels.Command[domain.Arrow],
		) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, err
		},
	}
}

func TestMarkUserInstalled_ARowThatIsListed_BelongsToThePerson(
	t *testing.T,
) {
	const old, next = domain.Namespace("github.com/u/r@stable"), domain.Namespace("github.com/u/r@nightly")
	axArrow := asynxHolding(t, []arrowcmds.AddArrow{{Namespace: old, DirectInstall: true}})
	previous, err := axArrow.Get(t.Context(), old.String())
	require.NoError(t, err)
	_, err = axArrow.SendWait(t.Context(), arrowcmds.Retarget{Previous: previous, Next: domain.Arrow{Namespace: next}})
	require.NoError(t, err)
	r := &arrowStoreMocks.MockCQRS{ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
		return []domain.Arrow{{Namespace: old}, {Namespace: next}}, nil
	}}

	require.NoError(t, arrowRepo.NewTestable(r, axArrow, nil, nil).MarkUserInstalled(t.Context(), old))

	switched, err := axArrow.Get(t.Context(), next.String())
	require.NoError(t, err)
	assert.Empty(t, switched.SwitchedFrom)
}
