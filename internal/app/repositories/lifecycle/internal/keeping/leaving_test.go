package keeping

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRequireGoing_WhoGoesAlongKeepsNothing(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		linked     []domain.Namespace
		dependents []domain.Namespace
		failing    string
		want       map[string]any
		err        error
	}{
		{name: "nobody names it"},
		{name: "its own extension names it", linked: []domain.Namespace{maps}, dependents: []domain.Namespace{maps}},
		{
			name:       "another arrow names it too",
			linked:     []domain.Namespace{maps},
			dependents: []domain.Namespace{idle, maps},
			want:       map[string]any{"namespaces": []string{idle.String()}},
			err:        apperrors.ErrDependentsExist,
		},
		{name: "its extensions can't be read", failing: "extensions", err: assert.AnError},
		{name: "who names it can't be read", failing: "dependents", err: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.linked, family.dependents = tc.linked, tc.dependents
			family.errors[tc.failing] = assert.AnError

			err := family.keeping().RequireGoing(t.Context(), server)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, detailOf(err))
		})
	}
}

func detailOf(
	err error,
) map[string]any {
	_, _, detail := apperrors.Describe(err)
	return detail
}

func TestLeaveWithFamily_WhoIsNeededStays(
	t *testing.T,
) {
	for name, dependents := range map[string][]domain.Namespace{"needed": {idle}, "not needed": nil} {
		t.Run(name, func(t *testing.T) {
			family := newFamily()
			family.linked, family.dependents = nil, dependents
			hasLeft := false

			err := family.keeping().LeaveWithFamily(t.Context(), server, func(context.Context) error {
				hasLeft = true
				return nil
			})

			assert.Equal(t, len(dependents) == 0, hasLeft)
			assert.Equal(t, len(dependents) == 0, err == nil)
		})
	}
}

func TestWhileNoneLeaves_OneAfterTheOther(
	t *testing.T,
) {
	keeping := newFamily().keeping()
	inside := 0
	most := 0
	ended := make(chan struct{})
	for range 8 {
		go func() {
			defer func() { ended <- struct{}{} }()
			assert.NoError(t, keeping.WhileNoneLeaves(func() error {
				inside++
				most = max(most, inside)
				inside--
				return nil
			}))
		}()
	}
	for range 8 {
		<-ended
	}

	assert.Equal(t, 1, most)
}
