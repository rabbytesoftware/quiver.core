package cataloguing_test

import (
	"context"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/cataloguing"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/door"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestRemove_OrdersTheRemovalOfTheFolderFirst(
	t *testing.T,
) {
	tests := []struct {
		name      string
		orderErr  error
		wantErrs  []error
		isRemoved bool
	}{
		{name: "it is written down", isRemoved: true},
		{name: "a row that can have no folder", orderErr: vault.ErrInvalidNamespace, isRemoved: true},
		{
			name:     "a list that can't be used",
			orderErr: vault.ErrFoldersUnreadable,
			wantErrs: []error{apperrors.ErrWorkDirUnavailable, vault.ErrFoldersUnreadable},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			_, err := axArrow.Send(context.Background(), addArrowCmd(testNs()))
			require.NoError(t, err)
			cat := cataloguing.New(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{OrderRemovalErr: tt.orderErr}, nil, nil, door.New())

			err = cat.Remove(context.Background(), testNs())

			requireEach(t, err, tt.wantErrs)
			assert.Equal(t, tt.isRemoved, err == nil)
			exists, err := axArrow.Exists(context.Background(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tt.isRemoved, !exists)
		})
	}
}

func requireEach(
	t *testing.T,
	err error,
	wanted []error,
) {
	t.Helper()
	for _, want := range wanted {
		require.ErrorIs(t, err, want)
	}
}
