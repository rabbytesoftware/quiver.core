package parentturn_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type rows map[domain.Namespace]*domain.Arrow

func (r rows) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	row, found := r[ns]
	if !found {
		return nil, apperrors.ErrNotFound
	}
	if row == nil {
		return nil, assert.AnError
	}
	return row, nil
}

func TestTakeFamily(
	t *testing.T,
) {
	const maps, server = domain.Namespace("github.com/acme/maps@stable"), domain.Namespace("github.com/acme/server@stable")
	extending := &domain.Arrow{Extends: &domain.Extends{Arrow: server.BareNamespace()}}
	testCases := []struct {
		name string
		rows rows
		held domain.Namespace
	}{
		{"an extension", rows{maps: extending}, server},
		{"an ordinary arrow", rows{maps: {}}, maps},
		{"one without a row", rows{}, maps},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			turns := parentturn.New(tc.rows)
			gone, leave := context.WithCancel(t.Context())
			leave()
			done, err := turns.TakeFamily(t.Context(), maps)
			require.NoError(t, err)

			_, waited := turns.Take(gone, tc.held)

			require.ErrorIs(t, waited, context.Canceled)
			done()
		})
	}
	_, err := parentturn.New(rows{maps: nil}).TakeFamily(t.Context(), maps)
	assert.ErrorIs(t, err, assert.AnError)
}

func TestParentTurn_IsOneForEveryVersion(
	t *testing.T,
) {
	turns := parentturn.New(rows{})
	done, err := turns.Take(t.Context(), "github.com/acme/server@stable")
	require.NoError(t, err)
	gone, leave := context.WithCancel(t.Context())
	leave()

	_, waited := turns.Take(gone, "github.com/acme/server@v1.*")
	other, otherErr := turns.Take(t.Context(), "github.com/acme/other@stable")
	done()
	again, err := turns.Take(t.Context(), "github.com/acme/server")

	require.ErrorIs(t, waited, context.Canceled)
	require.NoError(t, otherErr)
	require.NoError(t, err)
	other()
	again()
	assert.NotNil(t, again)
}
