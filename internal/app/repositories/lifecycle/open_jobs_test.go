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
	c.harness = newLifecycle(t, cataloguedArrow(), c.runtime, &mocks.MockGraph{})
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
	answers := make(chan downloadjob.Job, 1)
	go func() {
		job, _, err := c.lc.Update(t.Context(), row, nil)
		assert.NoError(t, err)
		answers <- job
	}()

	c.ended <- *c.state.runtime(row)

	job := <-answers
	assert.Equal(t, downloadjob.VerbUpdate, job.Verb)
	assert.NotEqual(t, c.installed.ID, job.ID)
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

func TestUpdate_AClientThatLeavesStopsWaiting(
	t *testing.T,
) {
	c := installConcluding(t)
	c.runEnds()
	gone, leave := context.WithCancel(t.Context())
	leave()

	_, _, err := c.lc.Update(gone, row, nil)

	require.ErrorIs(t, err, context.Canceled)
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
