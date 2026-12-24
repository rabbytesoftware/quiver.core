package jobrunner_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const fileSize = int64(10)

type work struct {
	verb string
	job  string
	end  chan error
}

type fakeCore struct {
	mu       sync.Mutex
	runtimes map[domain.Namespace]*domainRuntime.ArrowRuntime
	sizes    map[domain.Namespace]downloadjob.Size
	sizeErr  map[domain.Namespace]error
	orderErr error
	readErr  error
	verdicts []verdict
	refresh  []string
	works    chan work
	stopped  chan string
	holdSize bool
	stuck    chan struct{}
}

type verdict struct {
	target domain.Available
	moved  bool
	err    error
}

func (f *fakeCore) Orders(
	_ context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	return []domainRuntime.RunOrder{{Namespace: job.Namespace, JobID: job.ID, TargetRef: job.Target.Ref}}, f.orderErr
}

func (f *fakeCore) Judge(
	_ context.Context,
	job downloadjob.Job,
) (target domain.Available, moved bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.verdicts) == 0 {
		return job.Target, false, nil
	}
	next := f.verdicts[0]
	f.verdicts = f.verdicts[1:]
	return next.target, next.moved, next.err
}

func (f *fakeCore) Refresh(
	_ context.Context,
	job downloadjob.Job,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refresh = append(f.refresh, job.ID)
	return nil
}

func (f *fakeCore) CarryOut(
	ctx context.Context,
	job downloadjob.Job,
) error {
	err := f.await(ctx, "install", job.ID)
	if f.stuck != nil {
		<-f.stuck
	}
	return err
}

func (f *fakeCore) Fetch(
	ctx context.Context,
	order domainRuntime.RunOrder,
	report func(progress downloadjob.Progress),
) error {
	report(downloadjob.Progress{Files: 1, Received: fileSize / 2})
	return f.await(ctx, "fetch "+order.TargetRef, order.JobID)
}

func (f *fakeCore) FetchSize(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (downloadjob.Size, error) {
	if f.holdSize {
		if err := f.await(ctx, "size", order.JobID); err != nil {
			return downloadjob.Size{}, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	size, known := f.sizes[order.Namespace]
	if !known {
		size = downloadjob.Size{Files: 1, Total: new(fileSize)}
	}
	return size, f.sizeErr[order.Namespace]
}

func (f *fakeCore) GetRuntime(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return f.runtimes[ns], f.readErr
}

func (f *fakeCore) await(
	ctx context.Context,
	verb string,
	jobID string,
) error {
	started := work{verb: verb, job: jobID, end: make(chan error, 1)}
	f.works <- started
	select {
	case err := <-started.end:
		return err
	case <-ctx.Done():
		f.stopped <- verb + " " + jobID
		return ctx.Err()
	}
}

type harness struct {
	t       *testing.T
	core    *fakeCore
	queue   downloadqueue.DownloadQueue
	runner  jobrunner.JobRunner
	held    holding.Holding
	changes chan downloadjob.Queue
}

func newHarness(
	t *testing.T,
) *harness {
	t.Helper()
	folder := t.TempDir()
	queue, ready := mocks.NewDownloadQueue(t)
	h := &harness{
		t:       t,
		queue:   queue,
		held:    holding.New(filepath.Join(folder, "downloads")),
		changes: make(chan downloadjob.Queue, 1000),
		core: &fakeCore{
			runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{},
			sizes:    map[domain.Namespace]downloadjob.Size{},
			sizeErr:  map[domain.Namespace]error{},
			works:    make(chan work, 100),
			stopped:  make(chan string, 100),
		},
	}
	performers := map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}
	h.runner = jobrunner.New(queue, h.core, performers, h.held)
	require.NoError(t, queue.OnChanged(h.changed))
	ready()
	t.Cleanup(func() { require.NoError(t, h.runner.Stop(context.Background())) })
	return h
}

func (h *harness) changed(
	_ context.Context,
	queue downloadjob.Queue,
) {
	h.runner.Wake()
	h.changes <- queue
}

func (h *harness) start() {
	h.t.Helper()
	require.NoError(h.t, h.runner.Start(context.Background()))
}

func nsOf(
	id string,
) domain.Namespace {
	return domain.Namespace("github.com/acme/" + id + "@v1")
}

func (h *harness) enqueue(
	ids ...string,
) {
	h.t.Helper()
	for _, id := range ids {
		require.NoError(h.t, h.queue.Enqueue(h.t.Context(), downloadjob.Job{
			ID: id, Namespace: nsOf(id), Verb: downloadjob.VerbInstall,
			Target: domain.Available{Ref: "v1", Commit: "c1"}, Holding: h.held.Folder(nsOf(id)),
		}))
	}
}

func (h *harness) next(
	verb string,
	job string,
) work {
	h.t.Helper()
	started := <-h.core.works
	require.Equal(h.t, []string{verb, job}, []string{started.verb, started.job})
	return started
}

func (h *harness) nextTwo() map[string]work {
	started := make(map[string]work, 2)
	for range 2 {
		one := <-h.core.works
		started[one.verb+" "+one.job] = one
	}
	return started
}

func (h *harness) reach(
	id string,
	stage downloadjob.Stage,
) downloadjob.Job {
	return h.await(func(queue downloadjob.Queue) bool {
		job, _ := queue.Find(id)
		return job.Stage == stage
	}, id)
}

func (h *harness) await(
	matches func(queue downloadjob.Queue) bool,
	id string,
) downloadjob.Job {
	queue := <-h.changes
	for !matches(queue) {
		queue = <-h.changes
	}
	job, _ := queue.Find(id)
	return job
}

func (h *harness) stages() map[string]downloadjob.Stage {
	h.t.Helper()
	queue, err := h.queue.Queue(h.t.Context())
	require.NoError(h.t, err)
	stages := make(map[string]downloadjob.Stage, len(queue.Jobs))
	for _, job := range queue.Jobs {
		stages[job.ID] = job.Stage
	}
	return stages
}

func TestJobRunner_TheNextDownloadStartsWhileAnInstallIsStillGoing(
	t *testing.T,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a", "b")

	h.next("fetch v1", "a").end <- nil
	both := h.nextTwo()

	require.Contains(t, both, "install a")
	require.Contains(t, both, "fetch v1 b")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageInstalling, "b": downloadjob.StageDownloading,
	}, h.stages())

	both["fetch v1 b"].end <- nil
	second := h.next("install", "b")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageInstalling, "b": downloadjob.StageInstalling,
	}, h.stages(), "two arrows can be installing at once")

	second.end <- nil
	h.reach("b", downloadjob.StageDone)
	both["install a"].end <- nil
	h.reach("a", downloadjob.StageDone)
}

func TestJobRunner_AFinishedJobLeavesNoFolderAndAFailedOneDoes(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueue("a", "b")
	require.NoError(t, os.MkdirAll(h.held.Folder(nsOf("a")), 0o750))
	require.NoError(t, os.MkdirAll(h.held.Folder(nsOf("b")), 0o750))
	h.start()

	h.next("fetch v1", "a").end <- apperrors.ErrDownloadFailed
	h.next("fetch v1", "b").end <- nil
	h.next("install", "b").end <- nil
	h.reach("b", downloadjob.StageDone)
	h.enqueue("c")
	h.next("fetch v1", "c")

	assert.DirExists(t, h.held.Folder(nsOf("a")))
	assert.NoDirExists(t, h.held.Folder(nsOf("b")))
}

func TestJobRunner_StoppedBeforeItStarted_HasNothingToWaitFor(
	t *testing.T,
) {
	assert.NoError(t, newHarness(t).runner.Stop(t.Context()))
}

func TestJobRunner_StopGivesUpWithItsCaller(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.sizes[nsOf("a")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.start()
	h.enqueue("a")
	h.next("install", "a")
	gone, cancel := context.WithCancel(t.Context())
	cancel()

	err := h.runner.Stop(gone)
	if err != nil {
		require.ErrorIs(t, err, context.Canceled)
	}

	require.NoError(t, h.runner.Stop(t.Context()))
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages(),
		"a job stopped by the end of Core is judged at the next start")
}

type jobQueue = jobrunner.Queue

type unreadableQueue struct {
	jobQueue
}

func (unreadableQueue) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	return downloadjob.Queue{}, assert.AnError
}

func TestJobRunner_StopGivesUpAtItsDeadline(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.sizes[nsOf("a")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.core.stuck = make(chan struct{})
	h.start()
	h.enqueue("a")
	h.next("install", "a")
	late, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()

	require.ErrorIs(t, h.runner.Stop(late), context.DeadlineExceeded)

	close(h.core.stuck)
	require.NoError(t, h.runner.Stop(t.Context()))
}

type deafQueue struct {
	jobQueue
	asked  chan struct{}
	answer chan struct{}
}

func (q deafQueue) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	select {
	case q.asked <- struct{}{}:
	default:
		<-q.answer
	}
	return downloadjob.Queue{}, nil
}

func TestJobRunner_StopLeavesTimeForWhatStopsAfterIt(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		queue := deafQueue{asked: make(chan struct{}, 1), answer: make(chan struct{})}
		runner := jobrunner.New(queue, nil, nil, holding.New(t.TempDir()))
		require.NoError(t, runner.Start(t.Context()))
		synctest.Wait()
		began := time.Now()
		ctx, cancel := context.WithDeadline(t.Context(), began.Add(10*time.Second))
		defer cancel()

		err := runner.Stop(ctx)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 5*time.Second, time.Since(began))
		close(queue.answer)
		require.NoError(t, runner.Stop(t.Context()))
	})
}
