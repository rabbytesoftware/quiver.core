package retarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	stable  = domain.Namespace("github.com/user/app@stable")
	nightly = domain.Namespace("github.com/user/app@nightly")
	shop    = domain.Namespace("github.com/user/shop@stable")
	java    = domain.Namespace("github.com/user/java@v21")
	redis   = domain.Namespace("github.com/user/redis@v7")
	jobID   = "job-1"
)

type world struct {
	rows     map[domain.Namespace]*domain.Arrow
	runtimes map[domain.Namespace]*domainRuntime.ArrowRuntime
	folders  map[domain.Namespace]string
	moved    map[domain.Namespace]domain.Namespace
	ports    map[domain.Namespace]string
	outputs  map[domain.Namespace]string
	installs []domain.Namespace
	kept     map[domain.Namespace]manifest.Fetched
	names    *takenNames
	left     []domain.Namespace
	waiting  map[domain.Namespace]downloadjob.Job
	waitsFor domain.Namespace

	newest     manifest.Fetched
	needing    []domain.Namespace
	added      []domain.Namespace
	retired    []domain.Namespace
	marked     []domain.Namespace
	needed     []domain.Namespace
	isSettling bool
	isNeeded   bool
	outcome    domainRuntime.ExecutionOutcome
	failing    map[string]error
	calls      []string
	reasons    []error
	held       []domain.Namespace
	entered    int
	onCall     func(
		name string,
	)
}

func newWorld() *world {
	return &world{
		rows:     map[domain.Namespace]*domain.Arrow{stable: {Namespace: stable, UserInstalled: true}},
		runtimes: map[domain.Namespace]*domainRuntime.ArrowRuntime{stable: {Ref: stable, State: domain.ArrowStateReady}},
		folders:  map[domain.Namespace]string{stable: "saves"},
		ports:    map[domain.Namespace]string{stable: "7777"},
		outputs:  map[domain.Namespace]string{stable: "it ran"},
		kept:     map[domain.Namespace]manifest.Fetched{},
		names:    &takenNames{},
		newest:   versionOf(nightly, "c9"),
		outcome:  domainRuntime.ExecutionOutcomeSuccess,
		failing:  map[string]error{},
	}
}

func (w *world) retarget() *retarget {
	return New(w, w, w, w, w, w, w, w, w, w, w, w, w.names, w, w, func(domain.Namespace) bool { return w.isSettling }).(*retarget)
}

func switchOver(
	t *testing.T,
	r *retarget,
	job downloadjob.Job,
) error {
	t.Helper()
	if err := r.CarryOut(t.Context(), job); err != nil {
		return err
	}
	return r.Record(t.Context(), job)
}

func (w *world) call(
	name string,
) error {
	w.calls = append(w.calls, name)
	if w.onCall != nil {
		w.onCall(name)
	}
	return w.failing[name]
}

func switchJob() downloadjob.Job {
	return downloadjob.Job{
		ID: jobID, Namespace: stable, SwitchTo: nightly, Verb: downloadjob.VerbSwitch,
		Target: domain.Available{Ref: "nightly", Commit: "c9"},
	}
}

func TestPlan_NamesTheVersionAndWhatGoesWithTheOldOne(
	t *testing.T,
) {
	w := droppingRedis()

	got, isInstalled, err := w.retarget().Plan(t.Context(), downloadjob.Job{ID: jobID, Namespace: stable, SwitchTo: nightly})

	require.NoError(t, err)
	assert.True(t, isInstalled)
	assert.Equal(t, downloadjob.Job{
		ID: jobID, Namespace: stable, SwitchTo: nightly,
		Target: domain.Available{Ref: "nightly", Commit: "c9"}, Retired: []domain.Namespace{redis},
	}, got)
	assert.Equal(t, versionOf(nightly, "c9"), w.kept[stable])
}

func TestPlan_NoSuchVersion(
	t *testing.T,
) {
	w := newWorld()
	w.failing["fetch"] = apperrors.ErrChannelNotFound

	_, _, err := w.retarget().Plan(t.Context(), switchJob())

	assert.ErrorIs(t, err, apperrors.ErrChannelNotFound)
}

func TestRename_ARowNothingIsInstalledFrom(
	t *testing.T,
) {
	w := newWorld()
	w.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{}
	r := w.retarget()
	job, isInstalled, err := r.Plan(t.Context(), switchJob())
	require.NoError(t, err)
	assert.False(t, isInstalled)

	require.NoError(t, r.Rename(t.Context(), job))

	assert.Equal(t, []string{"folder", "retarget", "links of stable to nightly", "remove"}, w.calls)
	assert.Equal(t, afterTheSwitch().folders, w.folders)
	assert.Equal(t, afterTheSwitch().rows, w.rows)
	assert.True(t, w.names.areFree())
}

func TestPlan_ANameThatWasSwitchedToBefore_IsTaken(
	t *testing.T,
) {
	w := newWorld()
	w.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{}
	r := w.retarget()
	job, _, err := r.Plan(t.Context(), switchJob())
	require.NoError(t, err)
	require.NoError(t, r.Rename(t.Context(), job))
	w.rows[stable] = &domain.Arrow{Namespace: stable}
	w.rows[nightly].SwitchedFrom = ""

	_, _, err = r.Plan(t.Context(), switchJob())

	require.ErrorIs(t, err, apperrors.ErrAlreadyExists)
	assert.NotNil(t, w.rows[stable])
}

func TestRename_ACallerThatLeaves_StopsNothingHalfWay(
	t *testing.T,
) {
	w := newWorld()
	w.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{}
	r := w.retarget()
	job, _, err := r.Plan(t.Context(), switchJob())
	require.NoError(t, err)
	ctx, leave := context.WithCancel(t.Context())
	w.onCall = func(string) { leave() }

	require.NoError(t, r.Rename(ctx, job))

	assert.Equal(t, afterTheSwitch().rows, w.rows)
}

func TestRename_Refusals(
	t *testing.T,
) {
	tests := []struct {
		name  string
		spoil func(
			w *world,
		)
		want error
	}{
		{"the names are taken", func(w *world) { w.names.err = apperrors.ErrStateViolation }, apperrors.ErrStateViolation},
		{"the version can't be read again", func(w *world) { w.kept, w.failing["fetch"] = nil, assert.AnError }, assert.AnError},
		{"another arrow needs it by now", func(w *world) { w.needing = []domain.Namespace{shop} }, apperrors.ErrVersionNeeded},
		{
			"it was installed meanwhile",
			func(w *world) { w.runtimes[stable] = &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady} },
			apperrors.ErrStateViolation,
		},
		{"its folder can't be moved", failingAt("folder"), assert.AnError},
		{"the row can't be written", failingAt("retarget"), assert.AnError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld()
			w.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{}
			r := w.retarget()
			job, _, err := r.Plan(t.Context(), switchJob())
			require.NoError(t, err)
			tt.spoil(w)

			require.ErrorIs(t, r.Rename(t.Context(), job), tt.want)

			assert.NotNil(t, w.rows[stable])
			assert.Nil(t, w.rows[nightly])
			assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
		})
	}
}

func TestOrders_WhatIsAddedAndTheNewVersion(
	t *testing.T,
) {
	w := droppingRedis()
	w.kept[stable] = w.newest
	job := switchJob()
	job.Variables, job.Holding = map[string]string{"NAME": "home"}, "/held"

	got, err := w.retarget().PrepareOrders(t.Context(), job)

	require.NoError(t, err)
	assert.Equal(t, []domainRuntime.RunOrder{
		{Namespace: java, JobID: jobID},
		{
			Namespace: stable, Method: domain.MethodUpdate, Variables: map[string]string{"NAME": "home"},
			Manifest: w.newest.Arrow, TargetRef: "nightly", JobID: jobID, Holding: "/held",
		},
	}, got)
}

func TestOrders_WhatCannotBeRead(
	t *testing.T,
) {
	for _, name := range []string{"runtime", "fetch", "get", "compare", "orders"} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.failing[name] = assert.AnError

			_, err := w.retarget().PrepareOrders(t.Context(), switchJob())

			assert.ErrorIs(t, err, assert.AnError)
		})
	}
}

func TestJudge_AndWhatGoesThen(
	t *testing.T,
) {
	same, newer := domain.Available{Ref: "nightly", Commit: "c9"}, domain.Available{Ref: "nightly", Commit: "c10"}
	tests := []struct {
		name    string
		newest  string
		failing error
		want    domain.Available
		moved   bool
	}{
		{name: "it stands", newest: "c9", want: same},
		{name: "it moved", newest: "c10", want: newer, moved: true},
		{name: "the host is silent", newest: "c10", failing: assert.AnError, want: same},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := droppingRedis()
			w.newest = versionOf(nightly, tt.newest)
			w.failing["fetch"] = tt.failing
			r := w.retarget()

			got, moved, err := r.Judge(t.Context(), switchJob())

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.moved, moved)
		})
	}
}

func TestRetired_IsToldForTheTargetOfTheJob(
	t *testing.T,
) {
	w := droppingRedis()

	got, err := w.retarget().Retired(t.Context(), switchJob())

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{redis}, got)
}

func TestCarryOut_WhatFailsBeforeTheMoves_TakesBackWhatItAdded(
	t *testing.T,
) {
	tests := []struct {
		name  string
		spoil func(
			w *world,
		)
		want error
	}{
		{"a dependency can't be installed", failingAt("install added"), assert.AnError},
		{"the router doesn't answer", failingAt("settle ports"), assert.AnError},
		{"the run can't begin", failingAt("run"), assert.AnError},
		{"a step fails", func(w *world) { w.outcome = domainRuntime.ExecutionOutcomeFailed }, apperrors.ErrStepFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := droppingRedis()
			tt.spoil(w)
			before := *w.rows[stable]

			err := switchOver(t, w.retarget(), switchJob())

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, map[domain.Namespace]*domain.Arrow{stable: &before}, w.rows)
			assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
			assert.Equal(t, []domain.Namespace{redis}, w.staying())
			assert.Equal(t, []string{"record failure", "give back to stable", "badge stable"}, w.calls[len(w.calls)-3:])
			require.Len(t, w.reasons, 1)
			require.ErrorIs(t, w.reasons[0], tt.want)
			assert.True(t, w.names.areFree())
			assert.Empty(t, w.needed)
		})
	}
}

func TestCarryOut_WhatItAddsIsNeededWhileItRuns(
	t *testing.T,
) {
	w := droppingRedis()
	needed := map[string][]domain.Namespace{}
	w.onCall = func(name string) { needed[name] = w.needed }

	require.NoError(t, switchOver(t, w.retarget(), switchJob()))

	assert.Equal(t, []domain.Namespace{java}, needed["install added"])
	assert.Equal(t, []domain.Namespace{java}, needed["run"])
	assert.Empty(t, needed["folder"])
}

func TestCarryOut_CoreStopsWhileItRuns_LeavesTheRestToTheNextStart(
	t *testing.T,
) {
	w := droppingRedis()
	ctx, stop := context.WithCancel(t.Context())
	w.onCall = func(string) { stop() }
	w.outcome = domainRuntime.ExecutionOutcomeFailed

	require.Error(t, w.retarget().CarryOut(ctx, switchJob()))

	assert.NotContains(t, w.calls, "give back to stable")
	assert.Equal(t, []domain.Namespace{redis, java}, w.installs)
	assert.False(t, w.names.areFree())
}

func TestCarryOut_NotInstalledAnyMore_IsRefused(
	t *testing.T,
) {
	w := newWorld()
	w.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{}

	assert.ErrorIs(t, switchOver(t, w.retarget(), switchJob()), apperrors.ErrStateViolation)
}

func TestCarryOut_AndRecord_NamesOfAnotherSwitch(
	t *testing.T,
) {
	w := newWorld()
	w.names.err = apperrors.ErrStateViolation
	r := w.retarget()

	require.ErrorIs(t, switchOver(t, r, switchJob()), apperrors.ErrStateViolation)
	require.ErrorIs(t, r.Record(t.Context(), switchJob()), apperrors.ErrStateViolation)

	assert.Empty(t, w.calls)
}

func TestCarryOut_TheVersionCannotBeReadAnyMore(
	t *testing.T,
) {
	w := newWorld()
	w.failing["fetch"] = assert.AnError

	require.ErrorIs(t, switchOver(t, w.retarget(), switchJob()), assert.AnError)

	assert.True(t, w.names.areFree())
}

func TestOwns_OnlyTheRunsItBegan(
	t *testing.T,
) {
	w := newWorld()
	r := w.retarget()
	require.NoError(t, switchOver(t, r, switchJob()))

	assert.True(t, r.TakeEnd(domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{JobID: jobID}}))
	assert.False(t, r.TakeEnd(domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{JobID: "another"}}))
	assert.False(t, r.TakeEnd(domainRuntime.ArrowRuntime{}))
}

func TestRefreshVersion_OnlyWhileItsStepsRun(
	t *testing.T,
) {
	w := newWorld()
	r := w.retarget()
	_, isSwitching, err := r.RefreshVersion(t.Context(), stable)
	require.NoError(t, err)
	assert.False(t, isSwitching)
	asked := map[bool]error{}
	w.onCall = func(call string) {
		if call != "run" {
			return
		}
		version, _, err := r.RefreshVersion(t.Context(), stable)
		asked[version != nil] = err
		w.failing["fetch again"] = assert.AnError
		version, _, err = r.RefreshVersion(t.Context(), stable)
		asked[version != nil] = err
	}

	require.NoError(t, switchOver(t, r, switchJob()))

	assert.NoError(t, asked[true])
	assert.ErrorIs(t, asked[false], assert.AnError)
}

func TestRefresh_KeepsWhatWasReadAgain(
	t *testing.T,
) {
	w := newWorld()
	r := w.retarget()

	require.NoError(t, r.Refresh(t.Context(), switchJob()))

	assert.Equal(t, []byte("again"), w.kept[stable].Raw)
	assert.Equal(t, domain.SelectorPointerChannel, w.kept[stable].Arrow.SelectorKind)
	w.failing["fetch again"] = assert.AnError
	assert.ErrorIs(t, r.Refresh(t.Context(), switchJob()), assert.AnError)
}

func TestFinishRenames_NamesOfAJob_AreLeftToIt(
	t *testing.T,
) {
	for stage, want := range map[downloadjob.Stage]bool{downloadjob.StageInstalling: true, downloadjob.StageDone: false} {
		w := newWorld()
		w.rows[nightly] = &domain.Arrow{Namespace: nightly, SwitchedFrom: stable}
		w.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{}
		job := switchJob()
		job.Stage = stage

		w.retarget().FinishRenames(t.Context(), []downloadjob.Job{job})

		assert.Equal(t, want, w.rows[stable] != nil, stage)
	}
}

func (w *world) freeAt(
	at string,
	areFree *bool,
) func(
	call string,
) {
	return func(call string) { *areFree = *areFree && (call != at || w.names.areFree()) }
}

func TestPlan_WhoNeedsItCannotBeRead_IsRefused(
	t *testing.T,
) {
	for name, listed := range map[string]*domain.Arrow{"needed": nil, "get": {Namespace: nightly, SwitchedFrom: stable}} {
		w := newWorld()
		if listed != nil {
			w.rows[nightly] = listed
		}
		w.failing[name] = assert.AnError

		_, _, err := w.retarget().Plan(t.Context(), switchJob())

		assert.ErrorIs(t, err, assert.AnError, name)
	}
}
