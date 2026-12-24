package stepping_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/stepping"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestStepping_AJobCanBeCancelledOnlyWhileItsStepsRun(
	t *testing.T,
) {
	job := downloadjob.Job{ID: "a", Namespace: "h/u/r@stable"}
	jobs := stepping.New()
	ctx, stop := context.WithCancelCause(t.Context())

	assert.False(t, jobs.Cancel("a"))
	leave := jobs.Enter(job, stop)
	found, isRunning := jobs.Of(job.Namespace)
	assert.Equal(t, job, found)
	assert.True(t, isRunning)
	_, isRunning = jobs.Of("h/u/r@nightly")
	assert.False(t, isRunning)
	assert.True(t, jobs.Cancel("a"))
	assert.ErrorIs(t, context.Cause(ctx), downloadjob.ErrCancelled)
	leave()

	assert.False(t, jobs.Cancel("a"))
}
