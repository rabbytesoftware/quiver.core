package mocks_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockLifecycle_Dependents(
	t *testing.T,
) {
	broken := errors.New("disk full")
	needers := []domain.Namespace{"github.com/u/r@stable"}
	tests := []struct {
		name    string
		mock    mocks.MockLifecycle
		want    []domain.Namespace
		wantErr error
	}{
		{name: "nothing asked for"},
		{
			name: "what the test gives",
			mock: mocks.MockLifecycle{DependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
				return needers, broken
			}},
			want:    needers,
			wantErr: broken,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.mock.Dependents(context.Background(), "github.com/u/java@v17")

			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}
