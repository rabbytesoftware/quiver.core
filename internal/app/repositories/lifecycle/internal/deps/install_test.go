package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/kin"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

// refusedBrackets stands in for a row whose bracket the caller gave up
// waiting on.
type refusedBrackets struct {
	err error
}

func (b refusedBrackets) Open(context.Context, domain.Namespace) (func(), error) {
	return nil, b.err
}

type refusedBracketCase struct {
	name string
	plan models.Plan
}

func TestRuntimeInstall_BracketRefused_BeginsNothing(
	t *testing.T,
) {
	boom := errors.New("boom")
	dep := domain.Namespace("github.com/user/dep@stable")

	testCases := []refusedBracketCase{
		{name: "the row's own bracket"},
		{name: "a dependency's bracket", plan: models.Plan{{Namespace: dep, Type: domain.ToolDep}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkRefusedBracket(t, tc, boom) })
	}
}

func checkRefusedBracket(
	t *testing.T,
	tc refusedBracketCase,
	boom error,
) {
	began := false
	a := &mocks.MockArrow{ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return true, nil }}
	rt := &mocks.MockRuntime{
		BeginInstallFn: func(context.Context, domainRuntime.RunOrder) error {
			began = true
			return nil
		},
	}
	g := &mocks.MockGraph{ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) { return tc.plan, nil }}
	uc := newUC(a, rt, g)
	uc.deps.installPlanner.family.Brackets = refusedBrackets{err: boom}

	_, err := uc.Install(context.Background(), rollingRow, nil)

	require.ErrorIs(t, err, boom)
	assert.False(t, began)
}

type bracketStateCase struct {
	name     string
	second   domain.ArrowState
	stateErr error
	wantErr  error
}

func TestInstallOneDep_StateUnderTheBracket(
	t *testing.T,
) {
	boom := errors.New("boom")

	testCases := []bracketStateCase{
		{name: "installed meanwhile", second: domain.ArrowStateReady},
		{name: "unreadable", stateErr: boom, wantErr: boom},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkStateUnderTheBracket(t, tc) })
	}
}

func checkStateUnderTheBracket(
	t *testing.T,
	tc bracketStateCase,
) {
	reads := 0
	began := false
	rt := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			reads++
			if reads == 1 {
				return domain.ArrowStateAbsent, nil
			}
			return tc.second, tc.stateErr
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ch := make(chan domainRuntime.ArrowRuntime, 1)
			ch <- domainRuntime.ArrowRuntime{}
			return ch, func() {}, nil
		},
		BeginInstallFn: func(context.Context, domainRuntime.RunOrder) error {
			began = true
			return nil
		},
	}

	err := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).installOneDep(context.Background(), "github.com/user/dep@stable")

	if tc.wantErr != nil {
		require.ErrorIs(t, err, tc.wantErr)
	} else {
		require.NoError(t, err)
	}
	assert.False(t, began)
}

func TestRuntimeVerbs_UnresolvedNamespace_BeginNothing(t *testing.T) {
	a := &mocks.MockArrow{
		ResolveCataloguedFn: func(context.Context, domain.Namespace) (domain.Namespace, error) {
			return "", assert.AnError
		},
	}
	began := false
	rt := &mocks.MockRuntime{
		BeginStopFn: func(context.Context, domain.Namespace) error {
			began = true
			return nil
		},
		BeginUninstallFn: func(context.Context, domain.Namespace, map[string]string) error {
			began = true
			return nil
		},
	}
	uc := newUC(a, rt, &mocks.MockGraph{})

	require.ErrorIs(t, uc.Stop(context.Background(), "github.com/user/nope"), assert.AnError)
	require.ErrorIs(t, uc.Uninstall(context.Background(), "github.com/user/nope", nil), assert.AnError)
	assert.False(t, began)
}

func TestRuntimeOnEnded_Update_HandsOverToTheSettling(t *testing.T) {
	uc := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})
	ended := domainRuntime.ArrowRuntime{
		Ref:        rollingRow,
		LastReturn: &domainRuntime.Return{Method: domain.MethodUpdate, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	}

	uc.onRuntimeEnded(context.Background(), ended)

	assert.Equal(t, []domainRuntime.ArrowRuntime{ended}, uc.updatesEnded)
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
		AdvanceFn: func(
			_ context.Context,
			_ domain.Namespace,
			target domain.Available,
			_ *manifest.Fetched,
		) error {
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
	assert.Equal(t, append(want, "resolve deps", "resolve deps", "begin install"), calls)
}

func refusingWith(
	refused error,
) func(context.Context, domainRuntime.RunOrder) error {
	return func(context.Context, domainRuntime.RunOrder) error { return refused }
}

func TestInstallOneDep_AnExtensionKeepsTheReasonOfItsRefusal(
	t *testing.T,
) {
	missing := apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{"github.com/acme/server"})
	notAccepted := apperrors.NewExtensionNotAccepted(knownDep, nil)
	testCases := map[string]error{
		apperrors.CodeExtensionParentMissing: missing,
		apperrors.CodeExtensionNotAccepted:   notAccepted,
		apperrors.CodeDependencyFailed:       assert.AnError,
	}
	for wantCode, refused := range testCases {
		t.Run(wantCode, func(t *testing.T) {
			l := newLibrary()
			l.runtime.BeginInstallFn = refusingWith(refused)

			err := l.deps().installOneDep(t.Context(), installJob(), knownDep)

			code, _, _ := apperrors.Describe(err)
			assert.Equal(t, wantCode, code)
			assert.ErrorIs(t, err, refused)
		})
	}
}

func TestFinish_MarksTheParent(
	t *testing.T,
) {
	for _, markErr := range []error{nil, assert.AnError} {
		record := &kinRecord{markErr: markErr}

		err := newLibrary().depsWith(record).Finish(t.Context(), installJob())

		require.ErrorIs(t, err, markErr)
		assert.Equal(t, []domain.Namespace{rollingRow}, record.marked)
	}
}

func TestCarryOut_AQueuedJobNeedsAnArrowWhoseLastRunStillLives_SaysWhichProgram(
	t *testing.T,
) {
	l := needingWhatStillRuns(domain.ArrowStateAbsent)
	l.runtime.BeginInstallFn = func(
		_ context.Context,
		order domainRuntime.RunOrder,
	) error {
		return apperrors.NewProgramLeft(order.Namespace, 5000)
	}

	err := l.deps().CarryOut(t.Context(), installJob())

	code, sentence, detail := apperrors.Describe(err)
	assert.Equal(t, apperrors.CodeProgramLeft, code)
	assert.Contains(t, sentence, "process 5000")
	assert.Equal(t, map[string]any{"namespace": knownDep.String(), "pid": 5000}, detail)
}

func TestInstallOneDep_OneThatIsLeavingIsWaitedFor(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		stateErr error
		waitErr  error
		begun    int
		err      error
	}{
		{"it is gone and installed anew", nil, nil, 1, nil},
		{"its state can't be read", assert.AnError, nil, 0, assert.AnError},
		{"the wait is given up", nil, context.Canceled, 0, context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			begun := 0
			rt := installEnding(&begun)
			leaving(rt, tc.stateErr, tc.waitErr)

			err := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).installOneDep(t.Context(), neededNoMore)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.begun, begun)
		})
	}
}

func leaving(
	rt *mocks.MockRuntime,
	stateErr error,
	waitErr error,
) {
	state := domain.ArrowStateUninstalling
	rt.GetStateFn = func(
		context.Context,
		domain.Namespace,
	) (domain.ArrowState, error) {
		return state, stateErr
	}
	rt.AwaitUninstalledFn = func(
		context.Context,
		domain.Namespace,
	) error {
		state = domain.ArrowStateAbsent
		return waitErr
	}
}

func installEnding(
	begun *int,
) *mocks.MockRuntime {
	return &mocks.MockRuntime{
		ListenEndedFn: func(
			context.Context,
			domain.Namespace,
		) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ended := make(chan domainRuntime.ArrowRuntime, 1)
			ended <- domainRuntime.ArrowRuntime{}
			return ended, func() {}, nil
		},
		BeginInstallFn: func(
			context.Context,
			domainRuntime.RunOrder,
		) error {
			*begun++
			return nil
		},
	}
}

func TestCarryOut_TheLookWaitsMeanwhile(
	t *testing.T,
) {
	begun, looking := 0, &armedDropping{}
	uc := newUC(&mocks.MockArrow{}, installEnding(&begun), &mocks.MockGraph{})
	uc.deps.family.Dropping = looking
	uc.deps.family.Brackets = heldDuring{Brackets: uc.deps.family.Brackets, looking: looking}

	require.NoError(t, uc.deps.CarryOut(t.Context(), downloadjob.Job{Namespace: rollingRow}))

	assert.Equal(t, []string{"held", "opened", "released"}, looking.held)
}

type heldDuring struct {
	kin.Brackets
	looking *armedDropping
}

func (h heldDuring) Open(
	ctx context.Context,
	ns domain.Namespace,
) (func(), error) {
	h.looking.held = append(h.looking.held, "opened")
	return h.Brackets.Open(ctx, ns)
}
