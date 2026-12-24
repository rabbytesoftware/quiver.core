package uncatalogued_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/uncatalogued"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const bare = domain.Namespace("github.com/user/pkg")

func TestUncatalogued_Resolve(
	t *testing.T,
) {
	atRefFails := errors.New("no such ref")
	reflessFails := errors.New("host down")
	named := domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "At ref"}}
	selected := domain.Arrow{Namespace: bare.WithRef("v1.2.0"), ArrowMeta: domain.ArrowMeta{Name: "At target"}}
	refless := domain.Arrow{Namespace: bare.WithRef("stable"), ArrowMeta: domain.ArrowMeta{Name: "Default channel"}}

	testCases := []struct {
		name       string
		ns         domain.Namespace
		reflessErr error
		atRefErr   error
		selected   *domain.Arrow
		want       *domain.Arrow
		wantErr    error
	}{
		{name: "no ref follows the default channel", ns: bare, want: &refless},
		{name: "no ref and no answer", ns: bare, reflessErr: reflessFails, wantErr: reflessFails},
		{
			name: "a ref is read as it is",
			ns:   bare.WithRef("v1.0.0"),
			want: &domain.Arrow{Namespace: bare.WithRef("v1.0.0"), ArrowMeta: named.ArrowMeta},
		},
		{
			name:     "a selector no host serves is read at its target",
			ns:       bare.WithRef("v1.*"),
			atRefErr: atRefFails,
			selected: &selected,
			want:     &domain.Arrow{Namespace: bare.WithRef("v1.*"), ArrowMeta: selected.ArrowMeta},
		},
		{name: "no target either keeps the first error", ns: bare.WithRef("v9"), atRefErr: atRefFails, wantErr: atRefFails},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			u := uncatalogued.New(answering(refless, tc.reflessErr), answering(named, tc.atRefErr), selecting(tc.selected))

			got, err := u.Resolve(context.Background(), tc.ns)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestUncatalogued_Resolve_AtOnce_SharesOneResolution(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		const views = 6
		var resolutions atomic.Int32
		release := make(chan struct{})
		u := uncatalogued.New(heldUntil(release, &resolutions), nil, nil)
		answers := make(chan *domain.Arrow, views)
		for range views {
			go resolveInto(t, u, answers)
		}

		synctest.Wait()
		close(release)
		synctest.Wait()

		require.Len(t, answers, views)
		assert.Equal(t, int32(1), resolutions.Load())
		first, second := <-answers, <-answers
		assert.Equal(t, &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Shared"}}, first)
		assert.Equal(t, first, second)
		assert.NotSame(t, first, second, "each caller gets its own copy")
	})
}

func TestUncatalogued_Resolve_CallerLeaves_TheOthersKeepTheirAnswer(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		var resolutions atomic.Int32
		release := make(chan struct{})
		u := uncatalogued.New(heldUntil(release, &resolutions), nil, nil)
		ctx, leave := context.WithCancel(t.Context())
		left := make(chan error)
		go func() {
			_, err := u.Resolve(ctx, bare)
			left <- err
		}()
		synctest.Wait()
		answers := make(chan *domain.Arrow, 1)
		go resolveInto(t, u, answers)
		synctest.Wait()

		leave()
		require.ErrorIs(t, <-left, context.Canceled)
		close(release)

		assert.Equal(t, &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Shared"}}, <-answers)
		assert.Equal(t, int32(1), resolutions.Load())
	})
}

func answering(
	arrow domain.Arrow,
	err error,
) func(context.Context, domain.Namespace) (*domain.Arrow, error) {
	return func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		answer := arrow
		return &answer, err
	}
}

func selecting(
	arrow *domain.Arrow,
) func(context.Context, domain.Namespace) (*domain.Arrow, bool) {
	return func(context.Context, domain.Namespace) (*domain.Arrow, bool) { return arrow, arrow != nil }
}

func heldUntil(
	release <-chan struct{},
	resolutions *atomic.Int32,
) func(context.Context, domain.Namespace) (*domain.Arrow, error) {
	return func(context.Context, domain.Namespace) (*domain.Arrow, error) {
		resolutions.Add(1)
		<-release
		return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Shared"}}, nil
	}
}

func resolveInto(
	t *testing.T,
	u uncatalogued.Uncatalogued,
	answers chan<- *domain.Arrow,
) {
	arrow, err := u.Resolve(context.Background(), bare)
	assert.NoError(t, err)
	answers <- arrow
}
