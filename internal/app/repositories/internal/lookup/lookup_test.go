package lookup_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appmocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/lookup"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestKnown_LookupFailure_PropagatesTheError(
	t *testing.T,
) {
	locked := errors.New("database is locked")
	broken := &ucmocks.MockArrow{
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return nil, locked
		},
	}

	_, err := lookup.Known(broken)(context.Background(), domain.Namespace("github.com/u/r"))
	require.ErrorIs(t, err, locked)
}

func TestArrow_ReturnsAggregate(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	want := domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "pkg"}}

	get := lookup.Arrow(&appmocks.AsynxArrow{
		GetFn: func(_ context.Context, _ string) (domain.Arrow, error) {
			return want, nil
		},
	})

	got, err := get(context.Background(), ns)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, want, *got)
}

func TestArrow_PropagatesError(
	t *testing.T,
) {
	boom := errors.New("not found")
	get := lookup.Arrow(&appmocks.AsynxArrow{
		GetFn: func(_ context.Context, _ string) (domain.Arrow, error) {
			return domain.Arrow{}, boom
		},
	})

	_, err := get(context.Background(), domain.Namespace("github.com/user/pkg@v1.0.0"))
	assert.ErrorIs(t, err, boom)
}

func TestDependents_ExcludesNobody(
	t *testing.T,
) {
	var seenExclude domain.Namespace
	check := lookup.Dependents(&ucmocks.MockGraph{
		HasDependentsFn: func(_ context.Context, _, exclude domain.Namespace) (bool, error) {
			seenExclude = exclude
			return true, nil
		},
	})

	has, err := check(context.Background(), domain.Namespace("github.com/user/pkg@v1.0.0"))
	require.NoError(t, err)
	assert.True(t, has)
	assert.Equal(t, domain.Namespace(""), seenExclude)
}

func TestCatalog_ListsEveryArrow(
	t *testing.T,
) {
	var seenFilter *bool
	list := lookup.Catalog(&ucmocks.MockArrow{
		ListFn: func(_ context.Context, userInstalled *bool) ([]models.ArrowView, error) {
			seenFilter = userInstalled
			return []models.ArrowView{{Namespace: "github.com/user/pkg"}}, nil
		},
	})

	got, err := list(context.Background())
	require.NoError(t, err)
	assert.Len(t, got, 1)
	assert.Nil(t, seenFilter, "the runtime wants the whole catalog, not just what a user asked for")
}

func TestKnown_AnswersWhetherTheCatalogHasTheArrow(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		getErr error
		want   bool
	}{
		{name: "in the catalog", want: true},
		{name: "not in the catalog", getErr: apperrors.ErrNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			known, err := lookup.Known(getAnswering(tc.getErr))(context.Background(), domain.Namespace("github.com/u/r"))

			require.NoError(t, err)
			assert.Equal(t, tc.want, known)
		})
	}
}

func getAnswering(
	err error,
) *ucmocks.MockArrow {
	return &ucmocks.MockArrow{
		GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) { return &domain.Arrow{}, err },
	}
}

func TestParents(
	t *testing.T,
) {
	const crowbar = domain.Namespace("github.com/char2cs/crowbar")
	kept := []domain.Arrow{{Namespace: crowbar + "@stable"}, {Namespace: crowbar + "@nightly"}}
	unread := errors.New("unread")
	testCases := []struct {
		name       string
		kept       []domain.Arrow
		keptErr    error
		resolveErr error
		want       []domain.Arrow
		wantErr    error
	}{
		{name: "the versions this machine has", kept: kept, want: kept},
		{name: "one read from its host", want: []domain.Arrow{{Namespace: crowbar, ArrowMeta: domain.ArrowMeta{Name: "Crowbar"}}}},
		{name: "this machine cannot be read", keptErr: unread, wantErr: unread},
		{name: "its host cannot be read", resolveErr: unread, wantErr: unread},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			hosted := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Crowbar"}}
			cat := &ucmocks.MockArrow{ResolveManifestFn: always(hosted, tc.resolveErr)}
			cat.ParentVersionsFn = always(tc.kept, tc.keptErr)

			got, err := lookup.Parents(cat)(t.Context(), crowbar)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, got)
		})
	}
}

func always[T any](
	answer T,
	err error,
) func(context.Context, domain.Namespace) (T, error) {
	return func(context.Context, domain.Namespace) (T, error) {
		return answer, err
	}
}
