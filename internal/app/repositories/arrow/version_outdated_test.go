package arrow_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	runtimeRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestWithVersionOutdatedSync_RowSettling_LeavesTheBadgeToTheUpdate(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		settling bool
		want     domain.ArrowState
	}{
		{name: "an update is settling", settling: true, want: domain.ArrowStateReady},
		{name: "no update is settling", settling: false, want: domain.ArrowStateOutdated},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			ns := testNs()
			ahead := &domain.Available{Ref: "v2.0.0", Commit: "c2"}
			axArrow := newTestAsynxArrow(t)
			axRuntime := newTestAsynxRuntime(t)
			_, err := axArrow.Send(ctx, addArrowCmd(ns))
			require.NoError(t, err)
			require.NoError(t, runtimeRepo.MarkPreinstalled(axRuntime)(ctx, ns))
			cat := arrowRepo.NewTestable(installedAndBehind(ns, ahead), axArrow, nil, nil,
				arrowRepo.WithVersionOutdatedSync(runtimeRepo.SetVersionOutdated(axRuntime)))
			cat.HoldBadgeWhile(settles(ns, tc.settling))

			cat.CheckInstalledVersions(ctx)

			rt, err := axRuntime.Get(ctx, ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, rt.State)
			row, err := axArrow.Get(ctx, ns.String())
			require.NoError(t, err)
			assert.Equal(t, ahead, row.Available, "the finding is recorded either way")
		})
	}
}

func installedAndBehind(
	ns domain.Namespace,
	ahead *domain.Available,
) *arrowStoreMocks.MockCQRS {
	installed := domain.Arrow{InstalledAt: time.Unix(1, 0)}
	views := []models.ArrowView{{Versions: []models.VersionView{{Namespace: ns, Metadata: installed}}}}
	return &arrowStoreMocks.MockCQRS{
		ListFn:              func(context.Context, *bool) ([]models.ArrowView, error) { return views, nil },
		NeedsVersionCheckFn: func(context.Context, domain.Namespace, time.Time) (bool, error) { return true, nil },
		CheckDriftFn:        func(context.Context, domain.Arrow) (*domain.Available, bool) { return ahead, true },
	}
}

func settles(
	ns domain.Namespace,
	settling bool,
) func(domain.Namespace) bool {
	return func(got domain.Namespace) bool { return settling && got == ns }
}
