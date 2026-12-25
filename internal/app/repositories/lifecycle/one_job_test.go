package lifecycle_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type concluding struct {
	*harness

	installed downloadjob.Job
	ended     chan domainRuntime.ArrowRuntime
	state     *arrowState
	runtime   *mocks.MockRuntime
}

func installConcluding(
	t *testing.T,
) *concluding {
	t.Helper()
	return installConcludingWith(t, cataloguedArrow(), &mocks.MockGraph{})
}

func installConcludingWith(
	t *testing.T,
	arrow *mocks.MockArrow,
	graph *mocks.MockGraph,
) *concluding {
	t.Helper()
	c := &concluding{state: &arrowState{state: domain.ArrowStateAbsent}, ended: make(chan domainRuntime.ArrowRuntime, 1)}
	began := make(chan struct{}, 1)
	c.runtime = runtimeIn(c.state)
	c.runtime.BeginInstallFn = func(context.Context, domainRuntime.RunOrder) error {
		c.state.set(domain.ArrowStateInstalling, nil)
		began <- struct{}{}
		return nil
	}
	c.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return c.ended, func() {}, nil
	}
	c.harness = newLifecycle(t, arrow, c.runtime, graph)
	c.start(t)
	installed, _, err := c.lc.Install(t.Context(), row, nil)
	require.NoError(t, err)
	<-began
	c.installed = installed
	return c
}

func (c *concluding) runEnds() {
	c.state.set(domain.ArrowStateReady, &domainRuntime.Return{JobID: c.installed.ID, Outcome: domainRuntime.ExecutionOutcomeSuccess})
}

func TestUpdate_AskedForWhileAnInstallConcludes_GetsAJobOfItsOwn(
	t *testing.T,
) {
	c := installConcluding(t)
	c.runEnds()

	job, queued, err := c.lc.Update(t.Context(), row, nil)

	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, downloadjob.VerbUpdate, job.Verb)
	c.ended <- *c.state.runtime(row)
	assert.Equal(t, downloadjob.StageDone, c.ending(c.installed.ID).Outcome)
}

func TestUpdate_AskedForWhileTheMarkOfTheParentIsPutOff_WaitsBehindTheInstall(
	t *testing.T,
) {
	arrow, tried := cataloguedArrow(), make(chan struct{}, 10)
	arrow.MarkUserInstalledFn = func(_ context.Context, ns domain.Namespace) error {
		if ns == row {
			return nil
		}
		tried <- struct{}{}
		return assert.AnError
	}
	graph := &mocks.MockGraph{}
	graph.ParentOfFn = func(context.Context, domain.Namespace) (domain.Namespace, bool, error) {
		return "github.com/acme/server@stable", true, nil
	}
	c := installConcludingWith(t, arrow, graph)
	c.runEnds()
	c.ended <- *c.state.runtime(row)
	<-tried

	job, queued, err := c.lc.Update(t.Context(), row, nil)

	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, downloadjob.VerbUpdate, job.Verb)
	queue, err := c.queue.Queue(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []downloadjob.Stage{downloadjob.StageInstalling, downloadjob.StageQueued}, []downloadjob.Stage{queue.Jobs[0].Stage, queue.Jobs[1].Stage})
}

func TestUpdate_AskedForWhileAnInstallRuns_GetsTheJobOfTheInstall(
	t *testing.T,
) {
	c := installConcluding(t)

	job, queued, err := c.lc.Update(t.Context(), row, nil)

	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, c.installed.ID, job.ID)
	c.runEnds()
	c.ended <- *c.state.runtime(row)
}

func TestUpdate_ARuntimeThatCannotBeRead(
	t *testing.T,
) {
	c := installConcluding(t)
	read := c.runtime.GetRuntimeFn
	c.runtime.GetRuntimeFn = func(ctx context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		rt, _ := read(ctx, ns)
		return rt, assert.AnError
	}

	_, _, err := c.lc.Update(t.Context(), row, nil)

	require.ErrorIs(t, err, assert.AnError)
}

func TestUpdate_AskedForWhileAnInstallAddsWhatIsMissing_IsRefused(
	t *testing.T,
) {
	h := newLifecycle(t, cataloguedArrow(), runtimeIn(&arrowState{state: domain.ArrowStateReady}), &mocks.MockGraph{})
	missing := downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbInstall, Stage: downloadjob.StageQueued}
	require.NoError(t, h.queue.Enqueue(t.Context(), missing))

	_, queued, err := h.lc.Update(t.Context(), row, nil)

	require.ErrorIs(t, err, apperrors.ErrDownloadAlreadyInstalling)
	assert.False(t, queued)
}
