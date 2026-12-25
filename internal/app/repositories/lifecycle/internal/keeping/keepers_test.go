package keeping

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func isRedis(
	name domain.Namespace,
) bool {
	return name == redis
}

type keeper struct {
	runtime    *domainRuntime.ArrowRuntime
	runtimeErr error
	catalogErr error
}

func (k *keeper) keeping() *Keeping {
	arrow := &mocks.MockArrow{ListRowsFn: func(context.Context) ([]domain.Namespace, error) {
		return []domain.Namespace{nightlyRow}, k.catalogErr
	}}
	runtime := &mocks.MockRuntime{GetRuntimeFn: func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return k.runtime, k.runtimeErr
	}}
	return New(Sources{Rows: arrow, States: runtime}, domain.OSLinuxAMD64)
}

func TestKeepersOf(
	t *testing.T,
) {
	broken := errors.New("disk full")
	tests := []struct {
		name    string
		given   keeper
		want    []domain.Namespace
		wantErr error
	}{
		{name: "an arrow that never ran", want: []domain.Namespace{}},
		{name: "installed", given: keeper{runtime: keeperOf(domain.ArrowStateReady, redis)}, want: []domain.Namespace{nightlyRow}},
		{name: "keeps another", given: keeper{runtime: keeperOf(domain.ArrowStateReady, javaOld)}, want: []domain.Namespace{}},
		{name: "its files are gone", given: keeper{runtime: keeperOf(domain.ArrowStateAbsent, redis)}, want: []domain.Namespace{}},
		{
			name:  "keeps nothing",
			given: keeper{runtime: &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}},
			want:  []domain.Namespace{},
		},
		{name: "a catalog that can't be read", given: keeper{catalogErr: broken}, wantErr: broken},
		{name: "an arrow nobody can decode", given: keeper{runtimeErr: apperrors.ErrStateUnreadable}, want: []domain.Namespace{}},
		{name: "a runtime that can't be read", given: keeper{runtimeErr: broken}, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.given.keeping().keepersOf(t.Context(), isRedis)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}
