package mocks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockGraph_GetVersionDependents(
	t *testing.T,
) {
	broken := errors.New("disk full")
	needers := []domain.Namespace{"github.com/u/r@stable"}
	tests := []struct {
		name    string
		mock    mocks.MockGraph
		want    []domain.Namespace
		wantErr error
	}{
		{name: "nothing asked for"},
		{
			name: "what the test gives",
			mock: mocks.MockGraph{GetVersionDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
				return needers, broken
			}},
			want:    needers,
			wantErr: broken,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.mock.GetVersionDependents(context.Background(), "github.com/u/java@v17")

			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}
