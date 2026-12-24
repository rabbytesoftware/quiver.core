package lifecycle_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const switchedRow = domain.Namespace("github.com/user/app@nightly")

type switching struct {
	*harness

	arrow   *mocks.MockArrow
	runtime *mocks.MockRuntime
	state   *arrowState
	graph   *mocks.MockGraph
	began   chan domainRuntime.RunOrder
	ended   chan domainRuntime.ArrowRuntime
}

func switchingFrom(
	t *testing.T,
	state domain.ArrowState,
) *switching {
	t.Helper()
	s := &switching{
		arrow: cataloguedArrow(), state: &arrowState{state: state}, graph: &mocks.MockGraph{},
		began: make(chan domainRuntime.RunOrder, 1), ended: make(chan domainRuntime.ArrowRuntime, 1),
	}
	s.arrow.ExistsFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (bool, error) {
		return ns == row, nil
	}
	s.runtime = runtimeIn(s.state)
	s.runtime.BeginUpdateFn = func(
		_ context.Context,
		order domainRuntime.RunOrder,
	) error {
		s.began <- order
		return nil
	}
	s.runtime.ListenEndedFn = func(
		context.Context,
		domain.Namespace,
	) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return s.ended, func() {}, nil
	}
	s.harness = newLifecycle(t, s.arrow, s.runtime, s.graph)
	return s
}

func (s *switching) end(
	jobID string,
	outcome domainRuntime.ExecutionOutcome,
) {
	last := &domainRuntime.Return{Method: domain.MethodUpdate, JobID: jobID, Outcome: outcome}
	s.state.set(domain.ArrowStateReady, last)
	s.ended <- *s.state.runtime(row)
}

func waitingSwitch() downloadjob.Job {
	return downloadjob.Job{
		ID: "a", Namespace: row, Verb: downloadjob.VerbSwitch, SwitchTo: switchedRow,
		Target: domain.Available{Ref: "nightly", Commit: "c9"},
	}
}

func TestSwitch_IsAJobThatAsksOnce(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	vars := map[string]string{"PORT": "8080"}

	job, queued, err := s.lc.Switch(t.Context(), bareRow, "nightly", vars)
	require.NoError(t, err)
	assert.True(t, queued)
	again, queued, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	assert.True(t, queued)

	want := waitingSwitch()
	want.ID, want.QueuedAt, want.Variables = job.ID, job.QueuedAt, vars
	want.Holding, want.Stage = filepath.Join(s.root, vault.FolderName(row)), downloadjob.StageQueued
	assert.Equal(t, want, job)
	assert.Equal(t, job, again)
}

func TestSwitch_AnotherJobOfTheArrowWaits_IsRefused(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		first    downloadjob.Job
		selector string
		want     string
	}{
		{
			name:  "a switch while an update waits",
			first: downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbUpdate}, selector: "nightly",
			want: "waiting for its update",
		},
		{
			name:  "a switch to another version",
			first: waitingSwitch(), selector: "beta",
			want: "waiting for its switch to nightly",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := switchingFrom(t, domain.ArrowStateReady)
			require.NoError(t, s.queue.Enqueue(t.Context(), tc.first))

			_, _, err := s.lc.Switch(t.Context(), row, tc.selector, nil)

			require.ErrorIs(t, err, apperrors.ErrStateViolation)
			assert.ErrorContains(t, err, tc.want)
		})
	}
}

func TestUpdate_ASwitchWaits_IsRefused(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	require.NoError(t, s.queue.Enqueue(t.Context(), waitingSwitch()))

	_, _, err := s.lc.Update(t.Context(), row, nil)

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.ErrorContains(t, err, "waiting for its switch to nightly")
}

func TestSwitch_NothingInstalled_RenamesTheRowAtOnce(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateAbsent)

	job, queued, err := s.lc.Switch(t.Context(), row, "nightly", nil)

	require.NoError(t, err)
	assert.False(t, queued)
	assert.Equal(t, downloadjob.Job{Namespace: row, SwitchTo: switchedRow}, job)
	assert.Equal(t, []domain.Namespace{switchedRow}, s.arrow.Retargeted)
	assert.Empty(t, s.runtime.Inherited)
	_, found, err := s.queue.Find(t.Context(), row)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestSwitch_WhatNamesNothing_IsRefused(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		ns       domain.Namespace
		selector string
		want     error
	}{
		{name: "no selector", ns: row, want: apperrors.ErrInvalidNamespace},
		{name: "an arrow the library doesn't have", ns: "github.com/user/other", selector: "nightly", want: apperrors.ErrNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := switchingFrom(t, domain.ArrowStateReady)

			_, queued, err := s.lc.Switch(t.Context(), tc.ns, tc.selector, nil)

			require.ErrorIs(t, err, tc.want)
			assert.False(t, queued)
		})
	}
}

func TestSwitch_TheOldRowIsGone_ItsJobIsStillFound(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	require.NoError(t, s.queue.Enqueue(t.Context(), waitingSwitch()))
	s.arrow.ResolveCataloguedFn = func(
		context.Context,
		domain.Namespace,
	) (domain.Namespace, error) {
		return "", apperrors.ErrNotFound
	}

	got, queued, err := s.lc.Switch(t.Context(), row, "nightly", nil)

	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, "a", got.ID)
}

func (s *switching) verbs(
	ctx context.Context,
	ns domain.Namespace,
) map[string]error {
	_, _, install := s.lc.Install(ctx, ns, nil)
	_, _, update := s.lc.Update(ctx, ns, nil)
	_, recheck := s.lc.Recheck(ctx, ns)
	_, add := s.lc.EnterName("add", ns)
	return map[string]error{
		"install":   install,
		"update":    update,
		"recheck":   recheck,
		"add":       add,
		"uninstall": s.lc.Uninstall(ctx, ns, nil),
		"execute":   s.lc.Execute(ctx, ns, domain.MethodExecute, nil),
		"remove":    s.lc.Remove(ctx, ns),
		"stop":      s.lc.Stop(ctx, ns),
		"reset":     s.lc.Reset(ctx, ns),
	}
}

func TestSwitch_WhileItRuns_BothNamesAreHeld(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	s.start(t)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	order := <-s.began
	s.arrow.ResolveCataloguedFn = nil

	for _, ns := range job.Names() {
		for verb, err := range s.verbs(t.Context(), ns) {
			assert.ErrorIs(t, err, apperrors.ErrStateViolation, "%s %s", verb, ns)
		}
	}

	assert.Equal(t, job.ID, order.JobID)
	assert.True(t, s.lc.Settling(row))
	assert.True(t, s.lc.HoldBadge(switchedRow))
	s.end(job.ID, domainRuntime.ExecutionOutcomeSuccess)
	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, s.ending(job.ID))
	assert.False(t, s.lc.Settling(row))
	assert.False(t, s.lc.HoldBadge(switchedRow))
	assert.Equal(t, []domain.Namespace{switchedRow}, s.runtime.Inherited)
	assert.Equal(t, []domain.Namespace{switchedRow}, s.arrow.Retargeted)
}

func TestWithdraw_WhatARunningSwitchNeeds_Stays(
	t *testing.T,
) {
	added := domain.Namespace("github.com/user/tool@v1")
	s := switchingFrom(t, domain.ArrowStateReady)
	s.graph.DiffDepsFn = func(
		*domain.Arrow,
		*domain.Arrow,
	) models.DepDiff {
		return models.DepDiff{Added: []domain.Namespace{added}}
	}
	s.graph.DeclaredFn = func(
		*domain.Arrow,
	) []domain.Namespace {
		return []domain.Namespace{added}
	}
	s.start(t)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	<-s.began

	assert.ErrorIs(t, s.lc.Withdraw(t.Context(), added), apperrors.ErrDownloadAlreadyInstalling)

	s.end(job.ID, domainRuntime.ExecutionOutcomeSuccess)
	s.ending(job.ID)
	assert.NoError(t, s.lc.Withdraw(t.Context(), added))
}

func TestSwitch_ItsStepsFail_TheRowIsAsItWas(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	s.start(t)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	<-s.began

	s.end(job.ID, domainRuntime.ExecutionOutcomeFailed)

	assert.Equal(t, "step_failed", s.ending(job.ID).Code)
	assert.Empty(t, s.runtime.Inherited)
	assert.Empty(t, s.arrow.Retargeted)
	leave, err := s.lc.EnterName("add", switchedRow)
	require.NoError(t, err)
	leave()
}

func TestSwitch_ARefusalThatCameWhileItWaited_FailsTheJob(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	s.state.set(domain.ArrowStateRunning, nil)

	s.start(t)

	ending := s.ending(job.ID)
	assert.Equal(t, downloadjob.StageFailed, ending.Outcome)
	assert.Equal(t, "arrow_running", ending.Code)
	assert.Empty(t, s.began)
	assert.Empty(t, s.arrow.Retargeted)
}

func TestSwitch_LeftByCoresEnd_GoesOnOnceTheServerListens(
	t *testing.T,
) {
	testCases := []struct {
		name          string
		outcome       domainRuntime.ExecutionOutcome
		wantOutcome   downloadjob.Stage
		wantInherited []domain.Namespace
	}{
		{
			name: "its steps ended well", outcome: domainRuntime.ExecutionOutcomeSuccess,
			wantOutcome: downloadjob.StageDone, wantInherited: []domain.Namespace{switchedRow},
		},
		{
			name: "its steps were cut off", outcome: domainRuntime.ExecutionOutcomeFailed,
			wantOutcome: downloadjob.StageFailed,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := switchingFrom(t, domain.ArrowStateReady)
			require.NoError(t, s.queue.Enqueue(t.Context(), waitingSwitch()))
			s.advance(t, []downloadjob.Stage{downloadjob.StageInstalling})
			last := &domainRuntime.Return{Method: domain.MethodUpdate, JobID: "a", Outcome: tc.outcome}
			s.state.set(domain.ArrowStateReady, last)

			s.start(t)
			isHeld, moved := s.lc.Settling(row), len(s.runtime.Inherited)
			s.lc.GoOnWithJobs(t.Context())

			assert.True(t, isHeld)
			assert.Zero(t, moved)
			assert.Equal(t, tc.wantOutcome, s.ending("a").Outcome)
			assert.Equal(t, tc.wantInherited, s.runtime.Inherited)
			assert.Empty(t, s.began)
		})
	}
}

func TestCancelJob_WhileASwitchRuns_EndsItsSteps(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	s.start(t)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	<-s.began
	version, isSwitching, err := s.lc.RefreshSwitch(t.Context(), row)
	require.NoError(t, err)
	assert.True(t, isSwitching)
	assert.Equal(t, switchedRow, version.Namespace)

	require.NoError(t, s.lc.CancelJob(t.Context(), job.ID))

	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageCancelled}, s.ending(job.ID))
	assert.Empty(t, s.arrow.Retargeted)
	assert.False(t, s.lc.Settling(row))
}

func TestCancelJob_ThatWaits_LeavesTheQueue(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	require.NoError(t, s.queue.Enqueue(t.Context(), waitingSwitch()))

	require.NoError(t, s.lc.CancelJob(t.Context(), "a"))

	assert.ErrorIs(t, s.lc.CancelJob(t.Context(), "unknown"), apperrors.ErrDownloadNotFound)
	_, isWaiting, err := s.queue.Find(t.Context(), row)
	require.NoError(t, err)
	assert.False(t, isWaiting)
}

func (s *switching) leaveHalfARename() (removed *[]domain.Namespace) {
	removed = &[]domain.Namespace{}
	s.arrow.ListRowsFn = func(
		context.Context,
	) ([]domain.Namespace, error) {
		return []domain.Namespace{row, switchedRow}, nil
	}
	s.arrow.GetFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, SwitchedFrom: map[domain.Namespace]domain.Namespace{switchedRow: row}[ns]}, nil
	}
	s.arrow.RemoveFn = func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		*removed = append(*removed, ns)
		return nil
	}
	return removed
}

func TestGoOnWithJobs_ARenameThatWasCutOff_IsFinished(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateAbsent)
	removed := s.leaveHalfARename()

	s.lc.GoOnWithJobs(t.Context())

	assert.Equal(t, []domain.Namespace{row}, *removed)
}

func TestGoOnWithJobs_AQueueThatCannotBeRead_LeavesTheRenameToTheNextStart(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateAbsent)
	removed := s.leaveHalfARename()
	ctx, stop := context.WithCancel(t.Context())
	stop()

	s.lc.GoOnWithJobs(ctx)

	assert.Empty(t, *removed)
}

type racedQueue struct {
	jobQueue
	first downloadjob.Job
	asked int
}

func (q *racedQueue) Find(
	ctx context.Context,
	ns domain.Namespace,
) (job downloadjob.Job, isWaiting bool, err error) {
	q.asked++
	if q.asked <= looksBeforeEnqueue {
		return downloadjob.Job{}, false, nil
	}
	return q.jobQueue.Find(ctx, ns)
}

const looksBeforeEnqueue = 2

func TestSwitch_AnotherJobWasFaster_IsRefusedLikeAnyOther(
	t *testing.T,
) {
	other := waitingSwitch()
	other.SwitchTo = "github.com/user/app@beta"
	testCases := map[string]struct {
		first downloadjob.Job
		want  error
	}{
		"to the same version": {waitingSwitch(), nil},
		"to another version":  {other, apperrors.ErrStateViolation},
		"an update":           {downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbUpdate}, apperrors.ErrStateViolation},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			s := switchingFrom(t, domain.ArrowStateReady)
			require.NoError(t, s.queue.Enqueue(t.Context(), tc.first))
			raced := &racedQueue{jobQueue: s.queue}
			lc := lifecycle.New(s.arrow, s.runtime, s.graph, nil, nil, raced, t.TempDir(), &mocks.MockOwnRow{})

			job, queued, err := lc.Switch(t.Context(), row, "nightly", nil)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.want == nil, queued)
			assert.Equal(t, tc.want == nil, job.ID == "a")
		})
	}
}

func namedInFull(
	_ context.Context,
	ns domain.Namespace,
) (manifest.Fetched, error) {
	return manifest.Fetched{Arrow: &domain.Arrow{Namespace: ns.WithRef("c9f1e2d")}, Release: domain.Available{Ref: "c9f1e2d", Commit: "c9f1e2d"}}, nil
}

func TestSwitch_AShortCommitOrOneInCapitals_AnswersWithTheRowThatIsMade(
	t *testing.T,
) {
	want := row.WithRef("c9f1e2d")
	for _, selector := range []string{"c9f1", "C9F1E2D"} {
		renamed := switchingFrom(t, domain.ArrowStateAbsent)
		renamed.arrow.FetchVersionFn = namedInFull
		installed := switchingFrom(t, domain.ArrowStateReady)
		installed.arrow.FetchVersionFn = namedInFull

		once, queued, err := renamed.lc.Switch(t.Context(), row, selector, nil)
		require.NoError(t, err)
		assert.False(t, queued)
		first, _, err := installed.lc.Switch(t.Context(), row, selector, nil)
		require.NoError(t, err)
		again, _, err := installed.lc.Switch(t.Context(), row, selector, nil)
		require.NoError(t, err)

		assert.Equal(t, want, once.SwitchTo, selector)
		assert.Equal(t, want, first.SwitchTo, selector)
		assert.Equal(t, first, again, selector)
	}
}
