package settle

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRuntimeOnUpdateEnded_TargetUnchanged_AdvancesThenReconcilesTheBadge(t *testing.T) {
	a, rt, log := commitFixture(true, nil)
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onRuntimeEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

	assert.Equal(t, []string{"re-resolve c2", "advance c2", "reconcile badge"}, log.all())
}

type stampsNothingCase struct {
	name    string
	rt      domainRuntime.ArrowRuntime
	record  bool
	unmoved bool
	wantLog []string
}

func TestRuntimeOnUpdateEnded_StampsNothing(
	t *testing.T,
) {
	testCases := []stampsNothingCase{
		{
			name:    "target moved during the update",
			rt:      updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess),
			record:  true,
			wantLog: []string{"re-resolve c2", "restore c1", "reconcile badge"},
		},
		{
			name:    "update steps failed",
			rt:      updateEnded(rollingRow, domainRuntime.ExecutionOutcomeFailed),
			record:  true,
			unmoved: true,
			wantLog: []string{"restore c1", "reconcile badge"},
		},
		{
			name:    "no return recorded",
			rt:      domainRuntime.ArrowRuntime{Ref: rollingRow},
			record:  true,
			unmoved: true,
			wantLog: []string{"restore c1", "reconcile badge"},
		},
		{
			name:    "no update began toward a target",
			rt:      updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess),
			unmoved: true,
			wantLog: []string{"reconcile badge"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkStampsNothing(t, tc) })
	}
}

func checkStampsNothing(
	t *testing.T,
	tc stampsNothingCase,
) {
	a, rt, log := commitFixture(tc.unmoved, nil)
	uc := newUC(a, rt, &mocks.MockGraph{})
	if tc.record {
		uc.targets.Put(rollingRow, rollingTarget())
	}

	uc.onUpdateEnded(context.Background(), tc.rt)

	assert.Equal(t, tc.wantLog, log.all())
}

func TestRuntimeOnUpdateEnded_FailedUpdateReleasesTheRow(
	t *testing.T,
) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	uc := f.usecase()
	require.NoError(t, uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil))

	uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeFailed))

	_, remembered := uc.targets.Take(rollingRow)
	assert.False(t, remembered)
	require.NoError(t, uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil))
	assert.Equal(t, []string{
		"check available", "stage c2", "begin update",
		"check available", "stage c2", "begin update",
	}, f.log.all())
}

// A version check during the update may record a newer target on the row;
// the commit stamps the target the update actually ran.
func TestRuntimeOnUpdateEnded_CommitsTheTargetTheUpdateRan(t *testing.T) {
	a, rt, log := commitFixture(true, nil)
	a.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, Available: &domain.Available{Ref: "nightly-latest", Commit: "c3"}}, nil
	}
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

	assert.Equal(t, []string{"re-resolve c2", "advance c2", "reconcile badge"}, log.all())
}

func TestRuntimeOnUpdateEnded_AdvanceFails_BadgeStays(
	t *testing.T,
) {
	a, rt, log := commitFixture(true, nil)
	a.AdvanceFn = func(
		context.Context,
		domain.Namespace,
		domain.Available,
		*manifest.Fetched,
	) error {
		log.add("advance failed")
		return errors.New("fetch failed")
	}
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

	assert.Equal(t, []string{"re-resolve c2", "advance failed", "restore c1", "reconcile badge"}, log.all())
}

type restoreCase struct {
	name    string
	row     *domain.Arrow
	getErr  error
	restore error
	wantLog []string
}

func TestRuntimeOnUpdateEnded_NothingStamped_RestoresTheInstalledManifest(
	t *testing.T,
) {
	installed := &domain.Arrow{Resolved: domain.Resolved{Ref: "v1.2.0", Commit: "c120"}}
	testCases := []restoreCase{
		{name: "installed release restaged", row: installed, wantLog: []string{"restore v1.2.0@c120"}},
		{name: "a row nothing was kept for keeps the staged manifest", row: &domain.Arrow{Resolved: domain.Resolved{Ref: "v1.2.0"}}},
		{name: "a row that cannot be read restores nothing", getErr: assert.AnError},
		{name: "a restore that fails is only logged", row: installed, restore: assert.AnError, wantLog: []string{"restore v1.2.0@c120"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkRestores(t, tc) })
	}
}

func checkRestores(
	t *testing.T,
	tc restoreCase,
) {
	log := &callLog{}
	a := &mocks.MockArrow{
		GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) { return tc.row, tc.getErr },
		StageTargetFn: func(_ context.Context, _ domain.Namespace, target manifest.Fetched) (*domain.Arrow, error) {
			log.add("restore " + target.Release.Ref + "@" + target.Release.Commit)
			return nil, tc.restore
		},
	}
	uc := newUC(a, &mocks.MockRuntime{}, &mocks.MockGraph{})
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeFailed))

	assert.Equal(t, tc.wantLog, log.all())
}

func TestRuntimeOnUpdateEnded_ReconcileBadgeFails_IsOnlyLogged(t *testing.T) {
	a, rt, log := commitFixture(true, nil)
	rt.ReconcileVersionBadgeFn = func(context.Context, domain.Namespace) error {
		log.add("reconcile badge failed")
		return errors.New("event store down")
	}
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

	assert.Equal(t, []string{"re-resolve c2", "advance c2", "reconcile badge failed"}, log.all())
}

// quiver.core's own row settles like any other: the update run ends before
// the daemon is replaced, a success commits the target, and a rollback is put
// right by the old build adopting its own state at boot.
func TestRuntimeOnUpdateEnded_SelfNamespace_SettlesLikeAnyRow(t *testing.T) {
	self, _ := metadata.GetSelfNamespaces()
	selfRow := self.WithRef("stable")

	testCases := []struct {
		name    string
		outcome domainRuntime.ExecutionOutcome
		want    []string
	}{
		{name: "failed", outcome: domainRuntime.ExecutionOutcomeFailed, want: []string{"restore c1", "reconcile badge"}},
		{name: "succeeded", outcome: domainRuntime.ExecutionOutcomeSuccess, want: []string{"re-resolve c2", "advance c2", "reconcile badge"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a, rt, log := commitFixture(true, nil)
			uc := newUC(a, rt, &mocks.MockGraph{})
			uc.targets.Put(selfRow, rollingTarget())

			uc.onUpdateEnded(context.Background(), updateEnded(selfRow, tc.outcome))

			assert.Equal(t, tc.want, log.all())
		})
	}
}

func TestRuntimeOnUpdateEnded_CommitsOffTheDeliveringGoroutine(
	t *testing.T,
) {
	b := startBlockedCommit(t)

	assert.Empty(t, b.log.all(), "the handler returned before the commit did anything")
	close(b.release)
	b.usecase.commits.Wait()

	assert.Equal(t, []string{"re-resolve c2", "advance c2", "reconcile badge"}, b.log.all())
}

func TestRuntimeOnUpdateEnded_AHostThatDoesNotAnswer_RecordsWhatRan(
	t *testing.T,
) {
	a, rt, log := commitFixture(false, assert.AnError)
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

	assert.Equal(t, []string{"re-resolve c2", "advance c2", "reconcile badge"}, log.all())
}

func TestRuntimeOnUpdateEnded_CommitHasADeadline(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		a, rt, log := commitFixture(true, nil)
		a.AdvanceFn = func(
			ctx context.Context,
			_ domain.Namespace,
			_ domain.Available,
			_ *manifest.Fetched,
		) error {
			<-ctx.Done()
			return ctx.Err()
		}
		uc := newUC(a, rt, &mocks.MockGraph{})
		uc.targets.Put(rollingRow, rollingTarget())
		began := time.Now()

		uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

		assert.Equal(t, commitTimeout, time.Since(began))
		assert.Equal(t, []string{"re-resolve c2", "restore c1", "reconcile badge"}, log.all(),
			"nothing is stamped when the write times out, but the row is restored and its badge follows it")
	})
}

type blockedCommit struct {
	entered chan struct{}
	release chan struct{}
	aborted chan struct{}
	log     *callLog
	usecase *harness
}

func startBlockedCommit(
	t *testing.T,
) *blockedCommit {
	t.Helper()
	a, rt, log := commitFixture(true, nil)
	b := &blockedCommit{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		aborted: make(chan struct{}),
		log:     log,
	}
	a.TargetUnmovedFn = func(ctx context.Context, _ domain.Namespace, target domain.Available) (bool, error) {
		close(b.entered)
		select {
		case <-b.release:
			log.add("re-resolve " + target.Commit)
			return true, nil
		case <-ctx.Done():
			close(b.aborted)
			return false, ctx.Err()
		}
	}
	b.usecase = newDetachedUC(a, rt, &mocks.MockGraph{})
	b.usecase.targets.Put(rollingRow, rollingTarget())

	b.usecase.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))
	<-b.entered
	return b
}

func drainAsync(
	ctx context.Context,
	uc *harness,
) <-chan error {
	result := make(chan error, 1)
	go func() { result <- uc.Drain(ctx) }()
	synctest.Wait()
	return result
}

func TestRuntimeDrain_CommitInFlight_WaitsUntilItLands(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := startBlockedCommit(t)

		drained := drainAsync(t.Context(), b.usecase)
		assert.Empty(t, drained, "Drain waits while a commit is in flight")
		close(b.release)

		require.NoError(t, <-drained)
		assert.Equal(t, []string{"re-resolve c2", "advance c2", "reconcile badge"}, b.log.all(),
			"the commit must have landed by the time Drain returns")
	})
}

func TestRuntimeDrain_Timeout_AbortsTheCommitAndReportsIt(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := startBlockedCommit(t)
		ctx, cancel := context.WithCancel(t.Context())
		drained := drainAsync(ctx, b.usecase)

		cancel()

		require.ErrorIs(t, <-drained, context.Canceled)
		<-b.aborted
		b.usecase.commits.Wait()
		assert.Empty(t, b.log.all(), "an aborted commit stamps nothing")
	})
}

func TestRuntimeDrain_NothingInFlight_ReturnsAtOnce(t *testing.T) {
	testCases := []struct {
		name string
		ctx  func() context.Context
	}{
		{name: "live context", ctx: context.Background},
		{name: "context already done", ctx: func() context.Context {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			uc := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})

			require.NoError(t, uc.Drain(tc.ctx()))
			require.NoError(t, uc.Drain(tc.ctx()), "a second drain finds nothing left to wait for")
		})
	}
}

// Once a drain began no commit may start: its stores are about to close.
// The row stays outdated and the next update runs again.
func TestRuntimeDrain_RefusesCommitsAfterwards(t *testing.T) {
	a, rt, log := commitFixture(true, nil)
	uc := newUC(a, rt, &mocks.MockGraph{})
	require.NoError(t, uc.Drain(context.Background()))
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

	assert.Empty(t, log.all(), "a refused commit stamps nothing")
	assert.False(t, uc.Settling(rollingRow), "a refused commit leaves nothing settling")
	_, remembered := uc.targets.Take(rollingRow)
	assert.False(t, remembered, "the refused end still releases the row")
}

// A failed update commits nothing, so a drain refusing it has nothing to say.
func TestRuntimeDrain_FailedUpdateAfterwards_CommitsNothing(t *testing.T) {
	a, rt, log := commitFixture(true, nil)
	uc := newUC(a, rt, &mocks.MockGraph{})
	require.NoError(t, uc.Drain(context.Background()))
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeFailed))

	assert.Empty(t, log.all())
	assert.False(t, uc.Settling(rollingRow))
}

func TestRuntimeSettling_CoversTheWholeUpdateUntilItsCommitLands(
	t *testing.T,
) {
	b := startBlockedCommit(t)
	other := domain.Namespace("github.com/u/other@v1")

	assert.True(t, b.usecase.Settling(rollingRow), "a commit in flight is settling")
	assert.False(t, b.usecase.Settling(other), "only the committing row is settling")

	close(b.release)
	b.usecase.commits.Wait()

	assert.False(t, b.usecase.Settling(rollingRow), "a landed commit leaves nothing settling")
}

func TestRuntimeSettling_UpdateBegunButNotEnded(t *testing.T) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	uc := f.usecase()

	require.NoError(t, uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil))

	assert.True(t, uc.Settling(rollingRow), "an update whose end has not been handled is settling")
}

func TestRuntimeSettling_EndedWithoutCommit_IsNotSettling(t *testing.T) {
	testCases := []struct {
		name    string
		outcome domainRuntime.ExecutionOutcome
		record  bool
	}{
		{name: "failed update", outcome: domainRuntime.ExecutionOutcomeFailed, record: true},
		{name: "no target recorded", outcome: domainRuntime.ExecutionOutcomeSuccess},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a, rt, _ := commitFixture(true, nil)
			uc := newUC(a, rt, &mocks.MockGraph{})
			if tc.record {
				uc.targets.Put(rollingRow, rollingTarget())
			}

			uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, tc.outcome))

			assert.False(t, uc.Settling(rollingRow))
		})
	}
}

// Reset clears a runtime stuck mid-update, so the update it abandoned must
// not keep the row settling, or block the next update, forever.
func TestRuntimeReset_ReleasesTheRememberedTarget(t *testing.T) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	uc := f.usecase()
	require.NoError(t, uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil))

	require.NoError(t, uc.Reset(context.Background(), rollingRow))

	assert.False(t, uc.Settling(rollingRow))
	require.NoError(t, uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil),
		"the next update is admitted")
}

func TestRuntimeReset_ForgetFails_KeepsTheRememberedTarget(
	t *testing.T,
) {
	synctest.Test(t, checkForgetFailsKeepsTheTarget)
}

func checkForgetFailsKeepsTheTarget(
	t *testing.T,
) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	f.runtime.ForgetFn = func(context.Context, domain.Namespace) error { return errors.New("store down") }
	uc := f.usecase()
	require.NoError(t, uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil))

	require.Error(t, uc.Reset(context.Background(), rollingRow))

	assert.True(t, uc.Settling(rollingRow))
	err := uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
	uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeFailed))
}

func TestRuntimeDrain_Abort_CancelsARestoreAfterACommitTimeout(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		a, rt, _ := commitFixture(true, nil)
		a.AdvanceFn = func(
			ctx context.Context,
			_ domain.Namespace,
			_ domain.Available,
			_ *manifest.Fetched,
		) error {
			<-ctx.Done()
			return ctx.Err()
		}
		restoring := make(chan struct{})
		a.StageTargetFn = func(ctx context.Context, _ domain.Namespace, _ manifest.Fetched) (*domain.Arrow, error) {
			close(restoring)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		uc := newDetachedUC(a, rt, &mocks.MockGraph{})
		uc.targets.Put(rollingRow, rollingTarget())
		uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))
		<-restoring
		aborted := time.Now()
		gone, cancel := context.WithCancel(t.Context())
		cancel()

		require.ErrorIs(t, uc.Drain(gone), context.Canceled)

		uc.commits.Wait()
		assert.Zero(t, time.Since(aborted), "the restore ends with the drain and not at its own time limit")
	})
}

func TestRuntimeDrain_Begun_BracketRestoreIsRefused(
	t *testing.T,
) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	f.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, Resolved: domain.Resolved{Ref: "nightly-latest", Commit: "c1"}}, nil
	}
	uc := f.usecase()
	f.runtime.BeginUpdateFn = func(context.Context, domainRuntime.RunOrder) error {
		require.NoError(t, uc.Drain(context.Background()))
		return errors.New("refused")
	}

	require.Error(t, uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil))

	assert.NotContains(t, f.log.all(), "restore c1")
}

// A check held while the row settled may record a newer Available after the
// settle's own reconcile read the row: the settle re-derives the badge again
// before it lets the row go, and checks after that sync it themselves.
func TestRuntimeOnUpdateEnded_CheckHeldDuringTheReconcile_ReconcilesAgain(t *testing.T) {
	a, rt, log := commitFixture(true, nil)
	uc := newUC(a, rt, &mocks.MockGraph{})
	calls := 0
	rt.ReconcileVersionBadgeFn = func(context.Context, domain.Namespace) error {
		calls++
		log.add("reconcile badge")
		if calls == 1 {
			assert.True(t, uc.HoldBadge(rollingRow), "a check landing now is held")
		}
		return nil
	}
	uc.targets.Put(rollingRow, rollingTarget())

	uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

	assert.Equal(t, []string{"re-resolve c2", "advance c2", "reconcile badge", "reconcile badge"}, log.all())
	assert.False(t, uc.HoldBadge(rollingRow), "once settled, a check syncs the badge itself")
}

// A check held while the update ran is covered by the settle's own
// reconcile, which reads the row after it: the row is released after one
// reconcile, so a client that sees Ready can update again at once.
func TestRuntimeOnUpdateEnded_CheckHeldDuringTheRun_ReleasesAfterOneReconcile(t *testing.T) {
	a, rt, log := commitFixture(true, nil)
	uc := newUC(a, rt, &mocks.MockGraph{})
	settlingAtReconcile := []bool{}
	rt.ReconcileVersionBadgeFn = func(context.Context, domain.Namespace) error {
		log.add("reconcile badge")
		settlingAtReconcile = append(settlingAtReconcile, uc.Settling(rollingRow))
		return nil
	}
	uc.targets.Put(rollingRow, rollingTarget())
	require.True(t, uc.HoldBadge(rollingRow), "a detail read's check while the update runs is held")

	uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

	assert.Equal(t, []string{"re-resolve c2", "advance c2", "reconcile badge"}, log.all())
	assert.Equal(t, []bool{true}, settlingAtReconcile)
	assert.False(t, uc.Settling(rollingRow), "released right after its one reconcile")
}

func TestRuntimeExecute_Update_RestoreAfterFailure_ReconcilesTheBadge(
	t *testing.T,
) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	f.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, Resolved: domain.Resolved{Ref: "nightly-latest", Commit: "c1"}}, nil
	}
	uc := f.usecase()
	f.arrow.StageTargetFn = func(ctx context.Context, ns domain.Namespace, target manifest.Fetched) (*domain.Arrow, error) {
		if target.Release.Commit == "c1" {
			assert.True(t, uc.HoldBadge(ns), "a check landing during the restore is held")
		}
		return f.stage(ctx, ns, target)
	}
	f.runtime.BeginUpdateFn = func(context.Context, domainRuntime.RunOrder) error {
		return errors.New("refused")
	}
	reconciled := 0
	f.runtime.ReconcileVersionBadgeFn = func(context.Context, domain.Namespace) error {
		reconciled++
		return nil
	}

	require.Error(t, uc.Execute(context.Background(), rollingRow, domain.MethodUpdate, nil))

	assert.Equal(t, 1, reconciled, "the held check's badge is re-derived")
	assert.False(t, uc.HoldBadge(rollingRow), "nothing stays held once the restore settled")
}

func TestOutcome_TellsHowTheUpdateEnded(
	t *testing.T,
) {
	succeeded := updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess)
	failed := updateEnded(rollingRow, domainRuntime.ExecutionOutcomeFailed)
	testCases := []struct {
		name       string
		ended      domainRuntime.ArrowRuntime
		unmoved    bool
		unmovedErr error
		want       error
	}{
		{"kept", succeeded, true, nil, nil},
		{"its steps failed", failed, true, nil, apperrors.ErrStepFailed},
		{"the release moved while they ran", succeeded, false, nil, apperrors.ErrReleaseMoved},
		{"the release cannot be read again", succeeded, false, apperrors.ErrFetchFailed, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a, rt, _ := commitFixture(tc.unmoved, tc.unmovedErr)
			uc := newUC(a, rt, &mocks.MockGraph{})
			uc.targets.Put(rollingRow, rollingTarget())
			settled, stop := uc.settler.Outcome(rollingRow)
			defer stop()

			uc.onUpdateEnded(t.Context(), tc.ended)

			require.ErrorIs(t, <-settled, tc.want)
		})
	}
}

type recordCase struct {
	name     string
	commit   string
	getErr   error
	advance  error
	badge    error
	want     []string
	failsFor error
}

func TestRecord_TakesTheVersionWithoutAskingTheHost(
	t *testing.T,
) {
	testCases := []recordCase{
		{name: "not recorded yet", commit: "c1", want: []string{"advance c2", "reconcile badge"}},
		{name: "recorded before", commit: "c2", want: []string{"reconcile badge"}},
		{name: "the row cannot be read", getErr: assert.AnError, failsFor: assert.AnError},
		{name: "the row cannot be written", commit: "c1", advance: assert.AnError, want: []string{"advance c2"}, failsFor: assert.AnError},
		{name: "the badge cannot be written", commit: "c2", badge: assert.AnError, want: []string{"reconcile badge"}, failsFor: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkRecord(t, tc) })
	}
}

func checkRecord(
	t *testing.T,
	tc recordCase,
) {
	a, rt, log := commitFixture(true, nil)
	a.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, Resolved: domain.Resolved{Ref: "nightly-latest", Commit: tc.commit}}, tc.getErr
	}
	a.AdvanceFn = func(
		_ context.Context,
		_ domain.Namespace,
		target domain.Available,
		_ *manifest.Fetched,
	) error {
		log.add("advance " + target.Commit)
		return tc.advance
	}
	rt.ReconcileVersionBadgeFn = func(context.Context, domain.Namespace) error {
		log.add("reconcile badge")
		return tc.badge
	}

	err := newUC(a, rt, &mocks.MockGraph{}).settler.Record(t.Context(), rollingRow, rollingTarget())

	require.ErrorIs(t, err, tc.failsFor)
	assert.Equal(t, tc.want, log.all())
}

func TestRecordAndTheSettling_AdvanceWithTheKeptManifest(
	t *testing.T,
) {
	kept := &manifest.Fetched{Filename: "kept", Release: rollingTarget()}
	for name, act := range map[string]func(
		uc *harness,
	){
		"after a restart": func(
			uc *harness,
		) {
			assert.NoError(t, uc.settler.Record(t.Context(), rollingRow, rollingTarget()))
		},
		"after its steps": func(
			uc *harness,
		) {
			uc.targets.Put(rollingRow, rollingTarget())
			uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))
		},
	} {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, []*manifest.Fetched{kept}, advancedWith(t, kept, act))
		})
	}
}

func advancedWith(
	t *testing.T,
	kept *manifest.Fetched,
	act func(
		uc *harness,
	),
) (got []*manifest.Fetched) {
	t.Helper()
	a, rt, _ := commitFixture(true, nil)
	a.AdvanceFn = func(
		_ context.Context,
		_ domain.Namespace,
		_ domain.Available,
		known *manifest.Fetched,
	) error {
		got = append(got, known)
		return nil
	}
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.kept.TargetFn = func(
		ns domain.Namespace,
		release domain.Available,
	) *manifest.Fetched {
		assert.Equal(t, rollingRow, ns)
		assert.Equal(t, rollingTarget(), release)
		return kept
	}
	act(uc)
	return got
}

func TestRecord_ARowThatWasAdopted_FollowsTheBuildThatRuns(
	t *testing.T,
) {
	tests := map[string]struct {
		runs  string
		row   string
		badge error
		want  error
		log   []string
	}{
		"the build before the update runs":    {"c1", "c1", nil, apperrors.ErrInterrupted, []string{"restore c1", "reconcile badge"}},
		"the target runs":                     {"c2", "c2", nil, nil, []string{"reconcile badge"}},
		"the target runs, but wasn't adopted": {"c2", "c1", nil, nil, []string{"advance c2", "reconcile badge"}},
		"its badge can't be written yet":      {"c1", "c1", assert.AnError, assert.AnError, []string{"restore c1", "reconcile badge"}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			a, rt, log := commitFixture(true, nil)
			a.GetFn = installedAt(tc.row)
			rt.ReconcileVersionBadgeFn = adding(log, "reconcile badge", tc.badge)
			uc := newUC(a, rt, &mocks.MockGraph{})
			uc.settler.Adopted(rollingRow.BareNamespace(), tc.runs)

			require.ErrorIs(t, uc.settler.Record(t.Context(), rollingRow, rollingTarget()), tc.want)

			assert.Equal(t, tc.log, log.all())
		})
	}
}

func TestRecord_AnotherBuildThanBothRuns_KeepsNoManifest(
	t *testing.T,
) {
	a, rt, log := commitFixture(true, nil)
	a.GetFn = installedAt("c3")
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.kept.InstalledFn = func(
		domain.Namespace,
		domain.Available,
	) *manifest.Fetched {
		return nil
	}
	uc.kept.ForgetInstalledFn = func(
		domain.Namespace,
	) error {
		log.add("forget")
		return nil
	}
	uc.settler.Adopted(rollingRow, "c3")

	require.ErrorIs(t, uc.settler.Record(t.Context(), rollingRow, rollingTarget()), apperrors.ErrInterrupted)

	assert.Equal(t, []string{"forget", "reconcile badge"}, log.all())
}

func TestRecord_WhatIsInstalledCannotBeRestoredYet_IsAskedAgain(
	t *testing.T,
) {
	a, rt, log := commitFixture(true, nil)
	a.StageTargetFn = func(
		context.Context,
		domain.Namespace,
		manifest.Fetched,
	) (*domain.Arrow, error) {
		return nil, assert.AnError
	}
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.settler.Adopted(rollingRow, "c1")

	require.ErrorIs(t, uc.settler.Record(t.Context(), rollingRow, rollingTarget()), assert.AnError)

	assert.Empty(t, log.all())
}

func TestOnUpdateEnded_ARowThatWasAdopted_IsLeftToTheBuildThatRunsNext(
	t *testing.T,
) {
	tests := map[string]settlingAdopted{
		"Core leaves":             {rollingRow, Settler.Leave, []string{"reconcile badge"}, nil},
		"nothing takes over":      {rollingRow, func(Settler) {}, []string{"restore c1", "reconcile badge"}, []error{apperrors.ErrInterrupted}},
		"another arrow's row was": {"quiver/core", Settler.Leave, []string{"re-resolve c2", "advance c2", "reconcile badge"}, []error{nil}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			synctest.Test(t, tc.check)
		})
	}
}

type settlingAdopted struct {
	adopted  domain.Namespace
	moment   func(s Settler)
	want     []string
	outcomes []error
}

func (s settlingAdopted) check(
	t *testing.T,
) {
	a, rt, log := commitFixture(true, nil)
	uc := newUC(a, rt, &mocks.MockGraph{})
	uc.settler.Adopted(s.adopted, "c1")
	s.moment(uc.settler)
	uc.targets.Put(rollingRow, rollingTarget())
	outcome, stop := uc.settler.Outcome(rollingRow)
	defer stop()

	uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))
	synctest.Wait()

	assert.Equal(t, s.want, log.all())
	assert.False(t, uc.settler.Settling(rollingRow))
	require.Len(t, outcome, len(s.outcomes))
	for _, want := range s.outcomes {
		require.ErrorIs(t, <-outcome, want)
	}
}

func installedAt(
	commit string,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return func(
		_ context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, Resolved: domain.Resolved{Ref: "v1", Commit: commit}}, nil
	}
}

func adding(
	log interface {
		add(
			entry string,
		)
	},
	entry string,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return func(
		context.Context,
		domain.Namespace,
	) error {
		log.add(entry)
		return err
	}
}

type interruptedCase struct {
	name    string
	getErr  error
	stage   error
	badge   error
	want    error
	wantLog []string
}

func TestRestoreInterrupted_PutsBackWhatWasInstalled(
	t *testing.T,
) {
	testCases := []interruptedCase{
		{name: "restored", wantLog: []string{"restore c1", "reconcile badge"}},
		{name: "the row cannot be read", getErr: assert.AnError, want: assert.AnError},
		{name: "the row cannot be written", stage: assert.AnError, want: assert.AnError, wantLog: []string{"restore c1"}},
		{name: "the badge cannot be written", badge: assert.AnError, want: assert.AnError, wantLog: []string{"restore c1", "reconcile badge"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkInterrupted(t, tc) })
	}
}

func checkInterrupted(
	t *testing.T,
	tc interruptedCase,
) {
	a, rt, log := commitFixture(true, nil)
	row := &domain.Arrow{Namespace: rollingRow, Resolved: domain.Resolved{Ref: "nightly-latest", Commit: "c1"}}
	a.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return row, tc.getErr }
	a.StageTargetFn = func(_ context.Context, _ domain.Namespace, target manifest.Fetched) (*domain.Arrow, error) {
		log.add("restore " + target.Release.Commit)
		return target.Arrow, tc.stage
	}
	rt.ReconcileVersionBadgeFn = func(context.Context, domain.Namespace) error {
		log.add("reconcile badge")
		return tc.badge
	}

	err := newUC(a, rt, &mocks.MockGraph{}).settler.RestoreInterrupted(t.Context(), rollingRow)

	require.ErrorIs(t, err, tc.want)
	assert.Equal(t, tc.wantLog, log.all())
}

func TestSettler_WhatWasKeptGoesOnceItIsNoLongerNeeded(
	t *testing.T,
) {
	record := func(uc *harness) error { return uc.settler.Record(t.Context(), rollingRow, rollingTarget()) }
	restore := func(uc *harness) error { return uc.settler.RestoreInterrupted(t.Context(), rollingRow) }
	end := func(outcome domainRuntime.ExecutionOutcome) func(uc *harness) error {
		return func(uc *harness) error {
			uc.targets.Put(rollingRow, rollingTarget())
			uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, outcome))
			return nil
		}
	}
	unwritable := func(a *mocks.MockArrow) {
		a.StageTargetFn = func(context.Context, domain.Namespace, manifest.Fetched) (*domain.Arrow, error) {
			return nil, assert.AnError
		}
	}
	gone := func(a *mocks.MockArrow) {
		a.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, apperrors.ErrNotFound }
	}
	asItIs := func(*mocks.MockArrow) {}
	testCases := []struct {
		name  string
		hurt  func(a *mocks.MockArrow)
		do    func(uc *harness) error
		fails error
		goes  int
	}{
		{"the update is done", asItIs, end(domainRuntime.ExecutionOutcomeSuccess), nil, 1},
		{"the update failed and is restored", asItIs, end(domainRuntime.ExecutionOutcomeFailed), nil, 1},
		{"the update failed and cannot be restored", unwritable, end(domainRuntime.ExecutionOutcomeFailed), nil, 0},
		{"a finished update is recorded", asItIs, record, nil, 1},
		{"a cut-off update is restored", asItIs, restore, nil, 1},
		{"a cut-off update cannot be restored", unwritable, restore, assert.AnError, 0},
		{"the arrow is gone", gone, restore, apperrors.ErrNotFound, 1},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a, rt, _ := commitFixture(true, nil)
			tc.hurt(a)
			uc := newUC(a, rt, &mocks.MockGraph{})
			forgotten := countForgotten(uc.kept)

			require.ErrorIs(t, tc.do(uc), tc.fails)

			assert.Equal(t, tc.goes, *forgotten)
		})
	}
}

func countForgotten(
	kept *mocks.Manifests,
) *int {
	forgotten := new(int)
	kept.ForgetInstalledFn = func(domain.Namespace) error {
		*forgotten++
		return assert.AnError
	}
	return forgotten
}
