package runtime_test

import (
	"context"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestEndRuns_EndsWhatTheJobRuns(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateAbsent, nil)
	h.wizard.StartFn = func(
		ctx context.Context,
		_ wizard.RunRequest,
	) wizard.Execution {
		run := mocks.NewLiveExecution()
		context.AfterFunc(ctx, func() { run.End(domainRuntime.ExecutionOutcomeCancelled) })
		return run
	}
	ended, unsubscribe, err := h.repo.ListenEnded(t.Context(), gameServer)
	require.NoError(t, err)
	defer unsubscribe()
	order := installOrder(gameServer)
	order.JobID = "a"
	require.NoError(t, h.repo.BeginInstall(t.Context(), order))

	require.NoError(t, h.repo.EndRuns(t.Context(), "a"))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, (<-ended).LastReturn.Outcome)
}

func notWatched(
	t *testing.T,
	ax *appMocks.AsynxRuntime,
	listErr error,
) runtime.Runtime {
	t.Helper()
	f := catToFuncs(&runtimeMocks.MockArrow{})
	repo, err := runtime.NewTestable(ax, nil, successAssembler(), f.markInstalled, f.markUninstalled, f.markLastUsed, f.listArrows, func(
		context.Context,
	) ([]domain.Namespace, error) {
		return []domain.Namespace{gameServer}, listErr
	})
	require.NoError(t, err)
	return repo
}

func TestEndRuns_ARunThatIsNotWatchedYet_IsWaitedFor(
	t *testing.T,
) {
	running := domainRuntime.ArrowRuntime{Ref: gameServer, Execution: &domainRuntime.Execution{ID: "run", JobID: "a"}}
	testCases := []struct {
		name      string
		jobID     string
		isOver    bool
		readErr   error
		listenErr error
		listErr   error
		want      error
	}{
		{name: "it goes on", jobID: "a", want: context.Canceled},
		{name: "it ends", jobID: "a", isOver: true},
		{name: "it is one of another job", jobID: "b"},
		{name: "it can't be read", jobID: "a", readErr: assert.AnError, want: assert.AnError},
		{name: "it can't be heard", jobID: "a", listenErr: assert.AnError, want: assert.AnError},
		{name: "what runs can't be listed", jobID: "a", listErr: assert.AnError, want: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, leave := context.WithCancel(t.Context())
			defer leave()
			ended := make(chan asynxModels.Event[domainRuntime.ArrowRuntime], 1)
			ax := &appMocks.AsynxRuntime{}
			repo := notWatched(t, ax, tc.listErr)
			ax.ListenFn = hearing(ended, tc.listenErr)
			ax.GetFn = readingThen(running, tc.readErr, next(tc.isOver, ended, leave))

			assert.ErrorIs(t, repo.EndRuns(ctx, tc.jobID), tc.want)
		})
	}
}

func hearing(
	ended chan asynxModels.Event[domainRuntime.ArrowRuntime],
	err error,
) func(
	pattern string,
	count int,
) (<-chan asynxModels.Event[domainRuntime.ArrowRuntime], func(), error) {
	return func(
		string,
		int,
	) (<-chan asynxModels.Event[domainRuntime.ArrowRuntime], func(), error) {
		return ended, func() {}, err
	}
}

func readingThen(
	row domainRuntime.ArrowRuntime,
	err error,
	then func(),
) func(
	ctx context.Context,
	id string,
) (domainRuntime.ArrowRuntime, error) {
	return func(
		context.Context,
		string,
	) (domainRuntime.ArrowRuntime, error) {
		then()
		return row, err
	}
}

func next(
	isOver bool,
	ended chan asynxModels.Event[domainRuntime.ArrowRuntime],
	leave func(),
) func() {
	if isOver {
		return func() { ended <- asynxModels.Event[domainRuntime.ArrowRuntime]{} }
	}
	return leave
}
