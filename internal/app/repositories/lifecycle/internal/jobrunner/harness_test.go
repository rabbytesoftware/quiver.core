package jobrunner_test

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	queuemocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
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
	recorded []string
	recErr   error
	open     chan struct{}
	waits    chan string
	runtimes map[domain.Namespace]*domainRuntime.ArrowRuntime
	sizes    map[domain.Namespace]downloadjob.Size
	sizeErr  map[domain.Namespace]error
	orderErr error
	needs    map[domain.Namespace][]domain.Namespace
	restored []domain.Namespace
	restErr  error
	lisErr   error
	listened chan domain.Namespace
	ended    chan domainRuntime.ArrowRuntime
	readErr  error
	listErr  error
	rowErr   error
	settled  int
<<<<<<< HEAD
	onRead   func()
	onRecord func(
		job downloadjob.Job,
	) error
	verdicts  []verdict
	refresh   []string
	restores  chan domain.Namespace
	onRefresh func(
		ctx context.Context,
	) error
	works    chan work
	stopped  chan string
	holdSize bool
	stuck    chan struct{}
=======

	wasUnsettled bool
	verdicts     []verdict
	refresh      []string
	works        chan work
	stopped      chan string
	holdSize     bool
	stuck        chan struct{}
>>>>>>> 0bde1c23
}

type switchCore struct {
	*fakeCore

	held      []string
	holdErr   error
	retired   []domain.Namespace
	retireErr error
}

func (s *switchCore) Hold(
	_ context.Context,
	job downloadjob.Job,
) error {
	s.held = append(s.held, job.ID)
	return s.holdErr
}

func (s *switchCore) Retired(
	context.Context,
	downloadjob.Job,
) ([]domain.Namespace, error) {
	return s.retired, s.retireErr
}

type verdict struct {
	target domain.Available
	moved  bool
	err    error
}

func (f *fakeCore) PrepareOrders(
	_ context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	orders := make([]domainRuntime.RunOrder, 0, len(f.needs[job.Namespace])+1)
	for _, ns := range f.needs[job.Namespace] {
		orders = append(orders, domainRuntime.RunOrder{Namespace: ns, JobID: job.ID, TargetRef: "needed"})
	}
	return append(orders, domainRuntime.RunOrder{Namespace: job.Namespace, JobID: job.ID, TargetRef: job.Target.Ref}), f.orderErr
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
	ctx context.Context,
	job downloadjob.Job,
) error {
	f.mu.Lock()
	f.refresh = append(f.refresh, job.ID)
	f.mu.Unlock()
	if f.onRefresh == nil {
		return nil
	}
	return f.onRefresh(ctx)
}

func (f *fakeCore) Record(
	ctx context.Context,
	job downloadjob.Job,
) error {
	f.mu.Lock()
	f.recorded = append(f.recorded, job.ID)
	f.mu.Unlock()
	if f.onRecord != nil {
		return f.onRecord(job)
	}
	if err := f.whileOpen(ctx, job.ID); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.recErr
}

func (f *fakeCore) Restore(
	ctx context.Context,
	job downloadjob.Job,
) error {
	f.mu.Lock()
	f.restored = append(f.restored, job.Namespace)
	f.mu.Unlock()
	f.restores <- job.Namespace
	if err := f.whileOpen(ctx, job.ID); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.restErr
}

func (f *fakeCore) whileOpen(
	ctx context.Context,
	jobID string,
) error {
	if f.open == nil {
		return ctx.Err()
	}
	f.waits <- jobID
	select {
	case <-f.open:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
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

func (f *fakeCore) ListenEnded(
	_ context.Context,
	ns domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	f.listened <- ns
	return f.ended, func() {}, f.lisErr
}

func (f *fakeCore) GetRuntime(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	f.mu.Lock()
	rt, err := f.runtimes[ns], f.readErr
	f.mu.Unlock()
	if f.onRead != nil {
		f.onRead()
	}
	return rt, err
}

func (f *fakeCore) Lives(
	_ context.Context,
	job downloadjob.Job,
) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, rt := range f.runtimes {
		if rt != nil && rt.Execution != nil && rt.Execution.JobID == job.ID {
			return true, f.listErr
		}
	}
	return false, f.listErr
}

func (f *fakeCore) ownRowCanBeRead() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readErr = nil
}

func (f *fakeCore) settledTimes() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.settled
}

func (f *fakeCore) SettleRows(
	context.Context,
) (hasSettled bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.settled++
	hasSettled = f.wasUnsettled && f.rowErr == nil
	f.wasUnsettled = f.rowErr != nil
	return hasSettled, f.rowErr
}

func (f *fakeCore) becomes(
	ns domain.Namespace,
	runtime *domainRuntime.ArrowRuntime,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runtimes[ns] = runtime
}

func (f *fakeCore) restoredOnes() []domain.Namespace {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.restored)
}

func (f *fakeCore) refreshedOnes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.refresh)
}

func (f *fakeCore) nothingLeftToFetch(
	id string,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sizes[nsOf(id)] = downloadjob.Size{Total: new(int64)}
}

func (f *fakeCore) grow(
	id string,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sizes[nsOf(id)] = downloadjob.Size{Files: 1, Total: new(2 * fileSize)}
}

func (f *fakeCore) heal() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readErr, f.listErr, f.rowErr, f.recErr, f.restErr = nil, nil, nil, nil, nil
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

type brittleQueue struct {
	downloadqueue.DownloadQueue
	unwritable atomic.Bool
	unreadable atomic.Bool
	refused    chan string
<<<<<<< HEAD
	slow       atomic.Pointer[slowRead]
	onFinish   func()
}

type slowRead struct {
	taken chan struct{}
	letOn chan struct{}
}

func (r *slowRead) wait() {
	if r == nil {
		return
	}
	close(r.taken)
	<-r.letOn
}

func (q *brittleQueue) slowDown() *slowRead {
	next := &slowRead{taken: make(chan struct{}), letOn: make(chan struct{})}
	q.slow.Store(next)
	return next
=======
	advanced   chan string
>>>>>>> 0bde1c23
}

func (q *brittleQueue) Queue(
	ctx context.Context,
) (downloadjob.Queue, error) {
	if q.unreadable.Load() {
		q.refused <- "read"
		return downloadjob.Queue{}, assert.AnError
	}
	queue, err := q.DownloadQueue.Queue(ctx)
	q.slow.Swap(nil).wait()
	return queue, err
}

func (q *brittleQueue) Finish(
	ctx context.Context,
	id string,
	ending downloadjob.Ending,
) error {
	if q.onFinish != nil {
		q.onFinish()
	}
	if q.unwritable.Load() {
		q.refused <- "finish " + id
		return assert.AnError
	}
	return q.DownloadQueue.Finish(ctx, id, ending)
}

func (q *brittleQueue) Advance(
	ctx context.Context,
	id string,
	stage downloadjob.Stage,
) error {
	if q.unwritable.Load() {
		q.refused <- string(stage) + " " + id
		return assert.AnError
	}
	err := q.DownloadQueue.Advance(ctx, id, stage)
	if err == nil {
		q.advanced <- string(stage) + " " + id
	}
	return err
}

func (q *brittleQueue) awaitStage(
	stage downloadjob.Stage,
	id string,
) {
	wanted := string(stage) + " " + id
	for wanted != <-q.advanced {
		continue
	}
}

func (q *brittleQueue) RecordSteps(
	ctx context.Context,
	id string,
) error {
	if q.unwritable.Load() {
		q.refused <- "steps " + id
		return assert.AnError
	}
	return q.DownloadQueue.RecordSteps(ctx, id)
}

func (q *brittleQueue) heal() {
	q.unwritable.Store(false)
	q.unreadable.Store(false)
}

func openQueue(
	t *testing.T,
) *queuemocks.StoredQueue {
	t.Helper()
	queue, err := queuemocks.OpenQueue(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, queue.Close(context.Background())) })
	return queue
}

type rows map[domain.Namespace]domain.Namespace

func (r rows) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	parent, extends := r[ns]
	if !extends {
		return &domain.Arrow{}, nil
	}
	return &domain.Arrow{Extends: &domain.Extends{Arrow: parent.BareNamespace()}}, nil
}

func (r rows) ParentOf(
	_ context.Context,
	ns domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	parent, linked = r[ns]
	return parent, linked, nil
}

type harness struct {
<<<<<<< HEAD
	t        *testing.T
	core     *fakeCore
	switches *switchCore
	queue    *brittleQueue
	runner   jobrunner.JobRunner
	held     holding.Holding
	changes  chan downloadjob.Queue
	pauses   chan func()
	lasting  chan time.Duration
=======
	t       *testing.T
	core    *fakeCore
	queue   *brittleQueue
	runner  jobrunner.JobRunner
	held    holding.Holding
	turns   *parentturn.ParentTurn
	extends rows
	changes chan downloadjob.Queue
>>>>>>> 0bde1c23
}

func newHarness(
	t *testing.T,
) *harness {
	t.Helper()
	folder := t.TempDir()
	stored := openQueue(t)
	queue := &brittleQueue{DownloadQueue: stored, refused: make(chan string, 100), advanced: make(chan string, 1000)}
	h := &harness{
		t:       t,
		queue:   queue,
		extends: rows{},
		held:    holding.New(filepath.Join(folder, "downloads")),
		changes: make(chan downloadjob.Queue, 1000),
		pauses:  make(chan func(), 1000), lasting: make(chan time.Duration, 1000),
		core: &fakeCore{
			runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{},
			sizes:    map[domain.Namespace]downloadjob.Size{},
			sizeErr:  map[domain.Namespace]error{},
			works:    make(chan work, 100),
			stopped:  make(chan string, 100),
			listened: make(chan domain.Namespace, 100),
			ended:    make(chan domainRuntime.ArrowRuntime, 1),
			waits:    make(chan string, 100),
			restores: make(chan domain.Namespace, 100),
		},
	}
<<<<<<< HEAD
	h.switches = &switchCore{fakeCore: h.core}
	performers := map[downloadjob.Verb]jobrunner.Performer{
		downloadjob.VerbInstall: h.core, downloadjob.VerbUpdate: h.core, downloadjob.VerbSwitch: h.switches,
	}
	h.runner = jobrunner.New(queue, h.core, performers, h.held, h.core.Lives, h.core.SettleRows, h.after)
=======
	h.turns = parentturn.New(h.extends, h.extends)
	performers := map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core, downloadjob.VerbUpdate: h.core}
	h.runner = jobrunner.New(queue, h.core, performers, h.held, h.turns, h.core.Lives, h.core.SettleRows)
>>>>>>> 0bde1c23
	require.NoError(t, queue.OnChanged(h.changed))
	stored.Ready()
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

func (h *harness) after(
	pause time.Duration,
	then func(),
) {
	h.lasting <- pause
	h.pauses <- then
}

func (h *harness) refusal() string {
	for {
		select {
		case refused := <-h.queue.refused:
			return refused
		case then := <-h.pauses:
			then()
		}
	}
}

func (h *harness) endPauses() {
	go h.endEachPause()
}

func (h *harness) endEachPause() {
	for {
		select {
		case then := <-h.pauses:
			then()
		case <-h.t.Context().Done():
			return
		}
	}
}

func (h *harness) start() {
	h.runner.Recover(context.Background())
	h.runner.Start(context.Background())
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

func (h *harness) keepInstalled(
	ids ...string,
) {
	h.t.Helper()
	for _, id := range ids {
		installed := manifest.Fetched{Arrow: &domain.Arrow{Namespace: nsOf(id)}}
		require.NoError(h.t, h.held.KeepInstalled(nsOf(id), installed))
	}
}

func (h *harness) enqueueSwitch(
	id string,
) {
	h.t.Helper()
	require.NoError(h.t, h.queue.Enqueue(h.t.Context(), downloadjob.Job{
		ID: id, Namespace: nsOf(id), SwitchTo: nextOf(id), Verb: downloadjob.VerbSwitch,
		Target: domain.Available{Ref: "v2", Commit: "c2"}, Holding: h.held.Folder(nsOf(id)),
	}))
}

func nextOf(
	id string,
) domain.Namespace {
	return nsOf(id).WithRef("v2")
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
		begun := <-h.core.works
		started[begun.verb+" "+begun.job] = begun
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

func (h *harness) awaitTotal(
	id string,
) downloadjob.Job {
	return h.await(func(queue downloadjob.Queue) bool {
		job, _ := queue.Find(id)
		return job.Total != nil && *job.Total > fileSize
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
