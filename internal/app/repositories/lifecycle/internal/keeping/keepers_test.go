package keeping

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func isRedis(
	name domain.Namespace,
) bool {
	return name == redis
}

func TestKeepers_Of(
	t *testing.T,
) {
	broken := errors.New("disk full")
	tests := []struct {
		name    string
		given   retiring
		want    []domain.Namespace
		wantErr error
	}{
		{name: "an arrow that never ran", want: []domain.Namespace{}},
		{name: "installed", given: retiring{keeper: keeperOf(domain.ArrowStateReady, redis)}, want: []domain.Namespace{nightlyRow}},
		{name: "keeps another", given: retiring{keeper: keeperOf(domain.ArrowStateReady, javaOld)}, want: []domain.Namespace{}},
		{name: "its files are gone", given: retiring{keeper: keeperOf(domain.ArrowStateAbsent, redis)}, want: []domain.Namespace{}},
		{
			name:  "keeps nothing",
			given: retiring{keeper: &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}},
			want:  []domain.Namespace{},
		},
		{name: "a catalog that can't be read", given: retiring{catalogErr: broken}, wantErr: broken},
		{name: "an arrow nobody can decode", given: retiring{keeperErr: apperrors.ErrStateUnreadable}, want: []domain.Namespace{}},
		{name: "a runtime that can't be read", given: retiring{keeperErr: broken}, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k := &keepers{arrow: tt.given.arrow(), runtime: tt.given.runtime()}

			got, err := k.of(context.Background(), isRedis)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}
