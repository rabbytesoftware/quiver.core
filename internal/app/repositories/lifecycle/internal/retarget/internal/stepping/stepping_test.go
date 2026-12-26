package stepping_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/stepping"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type look struct {
	held   int
	onHeld func()
}

func (l *look) HoldLook() (release func()) {
	l.held++
	l.onHeld()
	return func() { l.held-- }
}

func TestStepping_AJobCanBeCancelledOnlyWhileItsStepsRun(
	t *testing.T,
) {
	job := downloadjob.Job{ID: "a", Namespace: "h/u/r@stable"}
	held := &look{onHeld: func() {}}
	jobs := stepping.New(held)
	ctx, stop := context.WithCancelCause(t.Context())

	assert.False(t, jobs.Cancel("a"))
	leave := jobs.Enter(job, stop)
	assert.Equal(t, 1, held.held)
	found, isRunning := jobs.Of(job.Namespace)
	assert.Equal(t, job, found)
	assert.True(t, isRunning)
	_, isRunning = jobs.Of("h/u/r@nightly")
	assert.False(t, isRunning)
	assert.True(t, jobs.Cancel("a"))
	assert.ErrorIs(t, context.Cause(ctx), downloadjob.ErrCancelled)
	leave()
	assert.Zero(t, held.held)

	assert.False(t, jobs.Cancel("a"))
}

func TestStepping_AJobThatWaitsForTheLookCanBeCancelled(
	t *testing.T,
) {
	ctx, stop := context.WithCancelCause(t.Context())
	held, isCancelled := &look{}, false
	jobs := stepping.New(held)
	held.onHeld = func() { isCancelled = jobs.Cancel("a") }

	jobs.Enter(downloadjob.Job{ID: "a", Namespace: "h/u/r@stable"}, stop)()

	assert.True(t, isCancelled)
	assert.ErrorIs(t, context.Cause(ctx), downloadjob.ErrCancelled)
	assert.Zero(t, held.held)
}
