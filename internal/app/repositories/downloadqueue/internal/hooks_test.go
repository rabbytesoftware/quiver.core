package downloadqueueinternal_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	downloadqueueinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type subscribed struct {
	asynx.Asynx[downloadjob.Queue]
	patterns []string
	handler  asynxModels.ProjectionHandler[downloadjob.Queue]
}

func (s *subscribed) Subscribe(
	pattern string,
	handler asynxModels.ProjectionHandler[downloadjob.Queue],
	_ ...asynxModels.SubscriptionOpt[downloadjob.Queue],
) (string, error) {
	s.patterns = append(s.patterns, pattern)
	s.handler = handler
	return "id", nil
}

type stored struct {
	queue downloadjob.Queue
	err   error
}

func (s *stored) read(
	context.Context,
) (downloadjob.Queue, error) {
	return s.queue, s.err
}

func holding(
	stage downloadjob.Stage,
	paused bool,
) *stored {
	return &stored{queue: downloadjob.Queue{Paused: paused, Jobs: []downloadjob.Job{{ID: "a", Stage: stage}}}}
}

func TestHooks_OnChanged_TellsTheQueueAsItIsStored(
	t *testing.T,
) {
	ax, current := &subscribed{}, holding(downloadjob.StageQueued, false)
	hooks := downloadqueueinternal.NewHooks(ax, current.read)
	var told []downloadjob.Queue
	require.NoError(t, hooks.OnChanged(func(_ context.Context, queue downloadjob.Queue) { told = append(told, queue) }))

	ax.handler(t.Context(), asynxModels.Event[downloadjob.Queue]{})
	hooks.Resized(t.Context())

	assert.Equal(t, []string{asynx.Topic("download.*.*")}, ax.patterns)
	assert.Equal(t, []downloadjob.Queue{current.queue, current.queue}, told)
}

func TestHooks_AQueueThatCannotBeRead_IsNotTold(
	t *testing.T,
) {
	ax, unreadable := &subscribed{}, &stored{err: assert.AnError}
	hooks := downloadqueueinternal.NewHooks(ax, unreadable.read)
	require.NoError(t, hooks.OnChanged(func(context.Context, downloadjob.Queue) { t.Error("a queue nobody read was told") }))
	require.NoError(t, hooks.OnProgress(func(context.Context, string, downloadjob.Progress) {
		t.Error("the progress of a queue nobody read was told")
	}))

	ax.handler(t.Context(), asynxModels.Event[downloadjob.Queue]{})
	hooks.Resized(t.Context())
	hooks.Progressed(t.Context(), "a", downloadjob.Progress{Received: 1})
}

type progressCase struct {
	name    string
	current *stored
	want    map[string]downloadjob.Progress
}

func TestHooks_Progressed_OnlyWhileTheJobDownloads(
	t *testing.T,
) {
	progress := downloadjob.Progress{Files: 1, Received: 5}
	testCases := []progressCase{
		{"downloading", holding(downloadjob.StageDownloading, false), map[string]downloadjob.Progress{"a": progress}},
		{"paused", holding(downloadjob.StageDownloading, true), map[string]downloadjob.Progress{}},
		{"queued", holding(downloadjob.StageQueued, false), map[string]downloadjob.Progress{}},
		{"installing", holding(downloadjob.StageInstalling, false), map[string]downloadjob.Progress{}},
		{"not in the queue", &stored{}, map[string]downloadjob.Progress{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkProgressed(t, tc, progress) })
	}
}

func checkProgressed(
	t *testing.T,
	tc progressCase,
	progress downloadjob.Progress,
) {
	told := map[string]downloadjob.Progress{}
	hooks := downloadqueueinternal.NewHooks(&subscribed{}, tc.current.read)
	require.NoError(t, hooks.OnProgress(func(_ context.Context, id string, one downloadjob.Progress) { told[id] = one }))

	hooks.Progressed(t.Context(), "a", progress)

	assert.Equal(t, tc.want, told)
}
