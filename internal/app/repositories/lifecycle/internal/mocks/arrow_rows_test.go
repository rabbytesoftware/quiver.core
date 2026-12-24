package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockArrow_ListRows(
	t *testing.T,
) {
	rows := []domain.Namespace{"github.com/u/r@stable"}
	tests := []struct {
		name string
		mock mocks.MockArrow
		want []domain.Namespace
	}{
		{name: "nothing asked for", want: []domain.Namespace{}},
		{
			name: "what the test gives",
			mock: mocks.MockArrow{ListRowsFn: func(context.Context) ([]domain.Namespace, error) { return rows, nil }},
			want: rows,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.mock.ListRows(context.Background())

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
