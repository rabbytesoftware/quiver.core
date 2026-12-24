package downloadqueue_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func waitsFor(
	name string,
) func(
	queue downloadjob.Queue,
) bool {
	return func(queue downloadjob.Queue) bool { return queue.Jobs[0].WaitingFor.String() == name }
}

func TestWaiting_IsToldWhenItBeginsAndWhenItEnds(
	t *testing.T,
) {
	folder := t.TempDir()
	ax := openAsynx(t, folder)
	queue, err := downloadqueue.New(ax)
	require.NoError(t, err)
	changes := make(chan downloadjob.Queue, 64)
	require.NoError(t, queue.OnChanged(func(_ context.Context, current downloadjob.Queue) { changes <- current }))
	ax.Ready()
	app := job("a").Namespace
	enqueue(t, queue, "a")
	require.ErrorIs(t, queue.AwaitClosing(t.Context(), "a", app), apperrors.ErrStateViolation)
	require.NoError(t, queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
	require.NoError(t, queue.EndWait(t.Context(), "a"), "it waits for nothing yet")

	require.NoError(t, queue.AwaitClosing(t.Context(), "a", app))
	waiting := await(t, changes, waitsFor(app.String()))
	facts := len(storedFacts(t, folder))
	require.NoError(t, queue.AwaitClosing(t.Context(), "a", app))
	require.Len(t, storedFacts(t, folder), facts, "it is said once")
	require.NoError(t, queue.EndWait(t.Context(), "a"))
	goingOn := await(t, changes, waitsFor(""))

	want := job("a")
	want.Stage = downloadjob.StageInstalling
	assert.Equal(t, downloadjob.Queue{Jobs: []downloadjob.Job{want}}, goingOn)
	want.WaitingFor = app
	assert.Equal(t, downloadjob.Queue{Jobs: []downloadjob.Job{want}}, waiting)
}

func TestWaiting_AfterItEnded_IsGone(
	t *testing.T,
) {
	queue := newQueue(t)
	enqueue(t, queue, "a")
	require.NoError(t, queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
	require.NoError(t, queue.AwaitClosing(t.Context(), "a", job("a").Namespace))

	require.NoError(t, queue.Finish(t.Context(), "a", downloadjob.Ending{Outcome: downloadjob.StageFailed}))

	ended, err := queue.Queue(t.Context())
	require.NoError(t, err)
	assert.Empty(t, ended.Jobs[0].WaitingFor)
}

func TestWaiting_OpenedAgain_IsStillKnown(
	t *testing.T,
) {
	folder := t.TempDir()
	before := openQueue(t, folder)
	enqueue(t, before, "a")
	require.NoError(t, before.Advance(t.Context(), "a", downloadjob.StageInstalling))
	require.NoError(t, before.AwaitClosing(t.Context(), "a", job("a").Namespace))
	require.NoError(t, before.Shutdown(t.Context()))

	found, _, err := openQueue(t, folder).Find(t.Context(), job("a").Namespace)

	require.NoError(t, err)
	assert.Equal(t, job("a").Namespace, found.WaitingFor)
}

func TestWaiting_UnreadableQueue(
	t *testing.T,
) {
	queue, err := downloadqueue.New(&mocks.Asynx{Asynx: openAsynx(t, t.TempDir()), GetErr: assert.AnError})
	require.NoError(t, err)

	require.ErrorIs(t, queue.AwaitClosing(t.Context(), "a", job("a").Namespace), assert.AnError)
	require.ErrorIs(t, queue.EndWait(t.Context(), "a"), assert.AnError)
}
