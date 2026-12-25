package stepping_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/stepping"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type look struct {
	held int
}

func (l *look) HoldLook() (release func()) {
	l.held++
	return func() { l.held-- }
}

func TestStepping_AJobCanBeCancelledOnlyWhileItsStepsRun(
	t *testing.T,
) {
	job := downloadjob.Job{ID: "a", Namespace: "h/u/r@stable"}
	held := &look{}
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
