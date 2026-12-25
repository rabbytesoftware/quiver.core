package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestRuntime_ClearVersionBadge_OutdatedWithoutDepSync_BecomesReady(t *testing.T) {
	ax := newTestAsynxRuntime(t)
	ns := testNs()
	seedState(t, ax, ns, domain.ArrowStateOutdated)
	repo := newRepoWithAssembler(t, ax, successAssembler())

	require.NoError(t, repo.ClearVersionBadge(context.Background(), ns))

	got, err := ax.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestRuntime_ClearVersionBadge_PendingDepSync_StaysOutdated(t *testing.T) {
	ax := newTestAsynxRuntime(t)
	ns := testNs()
	seedState(t, ax, ns, domain.ArrowStateReady)
	repo := newRepoWithAssembler(t, ax, successAssembler())
	require.NoError(t, repo.MarkOutdated(context.Background(), ns, []domain.Namespace{"a/b/c@v1"}, nil))
	ax.WaitPublish()

	require.NoError(t, repo.ClearVersionBadge(context.Background(), ns))

	got, err := ax.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateOutdated, got.State)
	require.NotNil(t, got.PendingDepSync)
}

func TestRuntime_ClearVersionBadge_NoOpStates(t *testing.T) {
	testCases := []struct {
		name  string
		seed  bool
		state domain.ArrowState
	}{
		{name: "ready stays ready", seed: true, state: domain.ArrowStateReady},
		{name: "running is not a badge", seed: true, state: domain.ArrowStateRunning},
		{name: "no aggregate grows none", seed: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := newTestAsynxRuntime(t)
			ns := testNs()
			if tc.seed {
				seedState(t, ax, ns, tc.state)
			}
			cleared := countTopic(t, ax, "runtime.outdated_cleared.*")
			repo := newRepoWithAssembler(t, ax, successAssembler())

			require.NoError(t, repo.ClearVersionBadge(context.Background(), ns))
			ax.WaitPublish()

			assert.Zero(t, cleared.Load())
			exists, err := ax.Exists(context.Background(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.seed, exists)
		})
	}
}

func TestRuntime_ClearVersionBadge_ClosedStore_ReturnsError(t *testing.T) {
	ax := newTestAsynxRuntime(t)
	ns := testNs()
	seedState(t, ax, ns, domain.ArrowStateOutdated)
	repo := newRepoWithAssembler(t, ax, successAssembler())
	require.NoError(t, ax.Shutdown(context.Background()))

	assert.Error(t, repo.ClearVersionBadge(context.Background(), ns))
}

func newRepoWithBadge(
	t *testing.T,
	w wizardPkg.Wizard,
	reconcile func(context.Context, domain.Namespace) error,
) runtime.Runtime {
	t.Helper()
	ax := newTestAsynxRuntime(t)
	seedReadyRuntime(t, ax, testNs())
	f := catToFuncs(&runtimeMocks.MockArrow{})
	repo, err := runtime.NewTestable(
		ax, w, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.listArrows,
		func(context.Context) ([]domain.Namespace, error) { return nil, nil },
		reconcile,
	)
	require.NoError(t, err)
	return repo
}

func badgesAfter(
	t *testing.T,
	begin func(runtime.Runtime, domain.Namespace) error,
	want int,
) []domain.Namespace {
	t.Helper()
	reconciled := make(chan domain.Namespace, 2)
	repo := newRepoWithBadge(t, &mocks.Wizard{StartFn: func(context.Context, wizardPkg.RunRequest) wizardPkg.Execution {
		return mocks.NewDoneExecution(domainRuntime.ExecutionOutcomeSuccess)
	}}, func(_ context.Context, ns domain.Namespace) error {
		reconciled <- ns
		return nil
	})
	ended, unsub, err := repo.ListenEnded(context.Background(), testNs())
	require.NoError(t, err)
	defer unsub()

	require.NoError(t, begin(repo, testNs()))
	<-ended
	got := make([]domain.Namespace, 0, want)
	for range want {
		got = append(got, <-reconciled)
	}
	require.NoError(t, repo.Shutdown(context.Background()))
	require.Empty(t, reconciled)
	return got
}

func TestRuntime_ExecutionEnd_ReconcilesTheBadgeExceptAfterAnUpdate(
	t *testing.T,
) {
	tests := []struct {
		name  string
		begin func(runtime.Runtime, domain.Namespace) error
		want  []domain.Namespace
	}{
		{name: "execute", begin: func(r runtime.Runtime, ns domain.Namespace) error {
			return r.BeginExecution(context.Background(), ns, domain.MethodExecute, nil)
		}, want: []domain.Namespace{testNs()}},
		{name: "update", begin: func(r runtime.Runtime, ns domain.Namespace) error {
			return r.BeginUpdate(context.Background(), domainRuntime.RunOrder{
				Namespace: ns, Method: domain.MethodUpdate, TargetRef: "v1.3.0",
			})
		}, want: []domain.Namespace{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, badgesAfter(t, tt.begin, len(tt.want)))
		})
	}
}

func reconcileInto(
	got *domain.Namespace,
	failure error,
) func(context.Context, domain.Namespace) error {
	return func(_ context.Context, ns domain.Namespace) error {
		*got = ns
		return failure
	}
}

func TestRuntime_ReconcileVersionBadge_RunsTheCatalogReconcile(
	t *testing.T,
) {
	boom := errors.New("catalog closed")
	tests := []struct {
		name string
		want error
	}{
		{name: "reconciled"},
		{name: "reconcile fails", want: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domain.Namespace("")
			repo := newRepoWithBadge(t, nil, reconcileInto(&got, tt.want))

			err := repo.ReconcileVersionBadge(context.Background(), testNs())

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, testNs(), got)
		})
	}
}
