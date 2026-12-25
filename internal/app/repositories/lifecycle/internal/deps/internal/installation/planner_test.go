package installation

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestPlanInstall_AsksAndChangesNothing(
	t *testing.T,
) {
	l := newLibrary()
	var asked domainRuntime.RunOrder
	l.runtime.PrepareFn = func(_ context.Context, order domainRuntime.RunOrder) error {
		asked = order
		return nil
	}
	began := false
	l.runtime.BeginInstallFn = func(context.Context, domainRuntime.RunOrder) error {
		began = true
		return nil
	}

	target, needed, err := l.installation().PlanInstall(t.Context(), rollingRow, map[string]string{"PORT": "1"})

	require.NoError(t, err)
	assert.True(t, needed)
	assert.Equal(t, recordedTarget, target)
	assert.Equal(t, domainRuntime.RunOrder{
		Namespace: rollingRow, Method: domain.MethodInstall, Variables: map[string]string{"PORT": "1"},
	}, asked)
	assert.False(t, began)
}

func TestPlanInstall_AnInstalledArrow_IsOnlyNeededForWhatItMisses(
	t *testing.T,
) {
	l := newLibrary()
	l.states[rollingRow] = domain.ArrowStateReady

	target, needed, err := l.installation().PlanInstall(t.Context(), rollingRow, nil)
	require.NoError(t, err)
	assert.True(t, needed)
	assert.Equal(t, recordedTarget, target)

	l.graph.ResolveFn = func(context.Context, domain.Namespace) (models.Plan, error) {
		return models.Plan{{Namespace: readyDep}}, nil
	}
	l.states[readyDep] = domain.ArrowStateInstalling
	_, needed, err = l.installation().PlanInstall(t.Context(), rollingRow, nil)
	require.NoError(t, err)
	assert.True(t, needed, "it waits for the other job")

	l.states[readyDep] = domain.ArrowStateReady
	target, needed, err = l.installation().PlanInstall(t.Context(), rollingRow, nil)
	require.NoError(t, err)
	assert.False(t, needed)
	assert.Equal(t, domain.Available{}, target)
}

func TestPlanInstall_Refused(
	t *testing.T,
) {
	noPlan := func(l *library) {
		l.graph.ResolveFn = func(context.Context, domain.Namespace) (models.Plan, error) { return nil, assert.AnError }
	}
	testCases := []struct {
		name    string
		state   domain.ArrowState
		arrange func(l *library)
		want    error
	}{
		{"its dependencies cannot be read", domain.ArrowStateAbsent, noPlan, assert.AnError},
		{"those of an installed one neither", domain.ArrowStateReady, noPlan, assert.AnError},
		{"a missing one cannot be read", domain.ArrowStateReady, func(l *library) {
			l.arrow.ExistsFn = func(context.Context, domain.Namespace) (bool, error) { return false, assert.AnError }
		}, assert.AnError},
		{"the run could not start", domain.ArrowStateAbsent, func(l *library) {
			l.runtime.PrepareFn = func(context.Context, domainRuntime.RunOrder) error { return apperrors.ErrMissingVariable }
		}, apperrors.ErrMissingVariable},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			l.states[rollingRow] = tc.state
			tc.arrange(l)

			target, needed, err := l.installation().PlanInstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.False(t, needed)
			assert.Equal(t, domain.Available{}, target)
		})
	}
}

func TestMarkWanted_AnUnreadableLibrary(
	t *testing.T,
) {
	l := newLibrary()
	l.arrow.ExistsFn = func(context.Context, domain.Namespace) (bool, error) { return false, assert.AnError }

	require.ErrorIs(t, l.installation().MarkWanted(t.Context(), rollingRow), assert.AnError)
}

type installJudgeCase struct {
	name       string
	state      domain.ArrowState
	target     domain.Available
	unmoved    bool
	unmovedErr error
	checkErr   error
	want       domain.Available
	wantMoved  bool
	wantErr    error
}

func TestJudge_AnInstallFollowsItsSelector(
	t *testing.T,
) {
	recorded, newer := recordedTarget, domain.Available{Ref: "nightly-latest", Commit: "c2"}
	testCases := []installJudgeCase{
		{name: "the same", target: recorded, unmoved: true, want: recorded},
		{name: "a newer one", target: recorded, want: newer, wantMoved: true},
		{name: "only a dependency was missing", state: domain.ArrowStateReady, target: recorded, want: recorded},
		{name: "a version without a commit", target: domain.Available{Ref: "v1"}, want: domain.Available{Ref: "v1"}},
		{name: "offline", target: recorded, unmovedErr: assert.AnError, want: recorded},
		{name: "what is there now cannot be read", target: recorded, checkErr: assert.AnError, wantErr: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkInstallJudge(t, tc, newer) })
	}
}

func checkInstallJudge(
	t *testing.T,
	tc installJudgeCase,
	newer domain.Available,
) {
	l := newLibrary()
	row := &domain.Arrow{Namespace: rollingRow, Resolved: recordedAt, Available: &newer}
	l.states[rollingRow] = tc.state
	l.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return row, nil }
	l.arrow.TargetUnmovedFn = func(context.Context, domain.Namespace, domain.Available) (bool, error) {
		return tc.unmoved, tc.unmovedErr
	}
	l.arrow.CheckAvailableFn = func(context.Context, domain.Namespace) (*domain.Available, error) { return &newer, tc.checkErr }
	l.arrow.AdvanceFn = func(_ context.Context, _ domain.Namespace, target domain.Available, _ *manifest.Fetched) error {
		row.Resolved = domain.Resolved{Ref: target.Ref, Commit: target.Commit}
		return nil
	}
	job := installJob()
	job.Target = tc.target

	target, moved, err := l.installation().Judge(t.Context(), job)

	require.ErrorIs(t, err, tc.wantErr)
	assert.Equal(t, tc.wantMoved, moved)
	assert.Equal(t, tc.want, target)
}

func TestJudge_AStateThatCannotBeRead(
	t *testing.T,
) {
	l := newLibrary()
	l.runtime.GetStateFn = failingFor(rollingRow)

	_, _, err := l.installation().Judge(t.Context(), installJob())

	require.ErrorIs(t, err, assert.AnError)
}

func TestRefresh_ReadsTheManifestOfEveryRowAgain(
	t *testing.T,
) {
	l := newLibrary()
	var refreshed []domain.Namespace
	l.arrow.RefreshToTargetFn = func(_ context.Context, ns domain.Namespace, target domain.Available) (*domain.Arrow, error) {
		assert.Equal(t, recordedTarget, target)
		refreshed = append(refreshed, ns)
		return nil, nil
	}

	require.NoError(t, l.installation().Refresh(t.Context(), installJob()))

	assert.Equal(t, []domain.Namespace{knownDep, rollingRow}, refreshed, "the one without a row was read from its server already")
}

func TestRefresh_ARowThatCannotBeRead(
	t *testing.T,
) {
	l := newLibrary()
	l.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }

	require.ErrorIs(t, l.installation().Refresh(t.Context(), installJob()), assert.AnError)
}

type freshTargetCase struct {
	name        string
	state       domain.ArrowState
	available   *domain.Available
	fresh       *domain.Available
	checkErr    error
	advanceErr  error
	getErr      error
	wantAdvance string
	wantErr     error
}

func TestRuntimeInstall_AbsentRowWithAvailable_InstallsTheTarget(
	t *testing.T,
) {
	recorded := &domain.Available{Ref: "v1.1.0", Commit: "c2"}
	fresher := &domain.Available{Ref: "v1.2.0", Commit: "c3"}
	boom := errors.New("boom")
	testCases := []freshTargetCase{
		{name: "absent with a release ahead", state: domain.ArrowStateAbsent, available: recorded, fresh: recorded, wantAdvance: "v1.1.0"},
		{name: "a newer release cut since the check", state: domain.ArrowStateAbsent, available: recorded, fresh: fresher, wantAdvance: "v1.2.0"},
		{name: "never installed with a release ahead", available: recorded, fresh: recorded, wantAdvance: "v1.1.0"},
		{name: "nothing ahead any more", state: domain.ArrowStateAbsent, available: recorded},
		{name: "the re-check cannot reach the remote", state: domain.ArrowStateAbsent, available: recorded, checkErr: apperrors.ErrFetchFailed, wantAdvance: "v1.1.0"},
		{name: "nothing recorded ahead", state: domain.ArrowStateAbsent},
		{name: "target has no manifest", state: domain.ArrowStateAbsent, available: recorded, fresh: recorded, advanceErr: apperrors.ErrNotFound, wantAdvance: "v1.1.0"},
		{name: "target unreachable", state: domain.ArrowStateAbsent, available: recorded, fresh: recorded, advanceErr: apperrors.ErrFetchFailed, wantAdvance: "v1.1.0"},
		{name: "advance refused", state: domain.ArrowStateAbsent, available: recorded, fresh: recorded, advanceErr: boom, wantAdvance: "v1.1.0", wantErr: boom},
		{name: "row unreadable", state: domain.ArrowStateAbsent, getErr: boom, wantErr: boom},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkFreshTarget(t, tc) })
	}
}

func checkFreshTarget(
	t *testing.T,
	tc freshTargetCase,
) {
	var calls []string
	a := &mocks.MockArrow{
		ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return true, nil },
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns, Available: tc.available}, tc.getErr
		},
		CheckAvailableFn: func(context.Context, domain.Namespace) (*domain.Available, error) {
			calls = append(calls, "check available")
			return tc.fresh, tc.checkErr
		},
		AdvanceFn: func(_ context.Context, _ domain.Namespace, target domain.Available, _ *manifest.Fetched) error {
			calls = append(calls, "advance to "+target.Ref)
			return tc.advanceErr
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return tc.state, nil },
		BeginInstallFn: func(context.Context, domainRuntime.RunOrder) error {
			calls = append(calls, "begin install")
			return nil
		},
	}
	g := &mocks.MockGraph{ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) {
		calls = append(calls, "resolve deps")
		return nil, nil
	}}

	began, err := newUC(a, rt, g).Install(context.Background(), rollingRow, nil)

	var want []string
	if tc.available != nil {
		want = append(want, "check available")
	}
	if tc.wantAdvance != "" {
		want = append(want, "advance to "+tc.wantAdvance)
	}
	if tc.wantErr != nil {
		require.ErrorIs(t, err, tc.wantErr)
		assert.Equal(t, want, calls)
		return
	}
	require.NoError(t, err)
	assert.True(t, began)
	assert.Equal(t, append(want, "resolve deps", "resolve deps", "resolve deps", "begin install"), calls)
}

func TestRuntimeInstall_NotExists(
	t *testing.T,
) {
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return false, nil },
	}
	uc := newUC(a, &mocks.MockRuntime{}, &mocks.MockGraph{})
	if _, err := uc.Install(context.Background(), "test/arrow@v1", nil); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestRuntimeInstall_ExistsError(
	t *testing.T,
) {
	expected := errors.New("exists error")
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return false, expected },
	}
	uc := newUC(a, &mocks.MockRuntime{}, &mocks.MockGraph{})
	if _, err := uc.Install(context.Background(), "test/arrow@v1", nil); !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestRuntimeInstall_GraphResolveError(
	t *testing.T,
) {
	expected := errors.New("graph error")
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
		GetFn:    func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) { return &domain.Arrow{}, nil },
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return nil, expected
		},
	}
	uc := newUC(a, &mocks.MockRuntime{}, g)
	if _, err := uc.Install(context.Background(), "test/arrow@v1", nil); !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestRuntimeInstall_ReadyArrow_IsIdempotent(
	t *testing.T,
) {
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateReady, nil
		},
		BeginInstallFn: func(_ context.Context, _ domainRuntime.RunOrder) error {
			t.Fatal("BeginInstall must not be called when arrow is already Ready")
			return nil
		},
	}
	uc := newUC(a, rt, g)
	if _, err := uc.Install(context.Background(), "test/arrow@v1", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRuntimeInstall_NoOpReturnsStartedFalse(
	t *testing.T,
) {
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateReady, nil
		},
	}
	uc := newUC(a, rt, g)

	started, err := uc.Install(context.Background(), "test/arrow@v1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if started {
		t.Fatal("expected started=false when arrow is already Ready")
	}
}

func TestRuntimeInstall_StartReturnsStartedTrue(
	t *testing.T,
) {
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
		GetFn:    func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) { return &domain.Arrow{}, nil },
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
	}
	uc := newUC(a, rt, g)

	started, err := uc.Install(context.Background(), "test/arrow@v1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !started {
		t.Fatal("expected started=true when a fresh install begins")
	}
}

func TestRuntimeInstall_MarksTheArrowUserInstalledFirst(
	t *testing.T,
) {
	var marked domain.Namespace
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
		MarkUserInstalledFn: func(_ context.Context, ns domain.Namespace) error {
			marked = ns
			return nil
		},
	}
	uc := newUC(a, &mocks.MockRuntime{}, &mocks.MockGraph{})

	_, _ = uc.Install(context.Background(), "test/arrow@v1", nil)

	if marked != "test/arrow@v1" {
		t.Fatalf("expected test/arrow@v1 to be marked user-installed, got %q", marked)
	}
}

func TestRuntimeInstall_MarkUserInstalledError(
	t *testing.T,
) {
	expected := errors.New("mark error")
	a := &mocks.MockArrow{
		ExistsFn:            func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
		MarkUserInstalledFn: func(_ context.Context, _ domain.Namespace) error { return expected },
	}
	uc := newUC(a, &mocks.MockRuntime{}, &mocks.MockGraph{})

	if _, err := uc.Install(context.Background(), "test/arrow@v1", nil); !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestRefresh_WhatIsMissingCannotBeTold(
	t *testing.T,
) {
	l := newLibrary()
	l.graph.ResolveFn = func(context.Context, domain.Namespace) (models.Plan, error) { return nil, assert.AnError }

	assert.ErrorIs(t, l.installation().Refresh(t.Context(), installJob()), assert.AnError)
}

type shutGate struct{}

func (shutGate) EnterNames(
	string,
	...domain.Namespace,
) (leave func(), err error) {
	return nil, apperrors.ErrStateViolation
}

func (shutGate) RefuseHeld(
	context.Context,
	string,
	[]domain.Namespace,
) error {
	return apperrors.ErrStateViolation
}

func TestPlanInstall_WhatItWouldInstallNeedsAHeldName_IsRefused(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateAbsent, domain.ArrowStateReady} {
		t.Run(string(state), func(t *testing.T) {
			l := newLibrary()
			l.states[rollingRow] = state
			i := l.installation()
			i.entrance = shutGate{}

			_, needed, err := i.PlanInstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, apperrors.ErrStateViolation)
			assert.False(t, needed)
		})
	}
}

func TestPlanInstall_WhatADependencyLeftStillRuns_IsRefusedAtOnce(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateAbsent, domain.ArrowStateReady} {
		t.Run(string(state), func(
			t *testing.T,
		) {
			_, _, err := needingWhatStillRuns(state).installation().PlanInstall(t.Context(), "a/app@v1", nil)

			_, _, detail := apperrors.Describe(err)
			require.ErrorIs(t, err, apperrors.ErrProgramLeft)
			assert.Equal(t, map[string]any{"namespace": knownDep.String(), "pid": 5000}, detail)
		})
	}
}

func needingWhatStillRuns(
	state domain.ArrowState,
) *library {
	l := newLibrary()
	l.runtime.GetStateFn = func(
		context.Context,
		domain.Namespace,
	) (domain.ArrowState, error) {
		return state, nil
	}
	l.graph.ResolveFn = planning(models.Plan{{Namespace: knownDep}}, nil)
	l.runtime.RequireEndedFn = func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		return apperrors.NewProgramLeft(ns, 5000)
	}
	return l
}

func planning(
	plan models.Plan,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (models.Plan, error) {
		return plan, err
	}
}
