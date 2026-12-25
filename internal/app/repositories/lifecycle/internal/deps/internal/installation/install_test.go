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

type refusedBrackets struct {
	err error
}

func (b refusedBrackets) Open(
	context.Context,
	domain.Namespace,
) (func(), error) {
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
	uc.open = refusedBrackets{err: boom}.Open

	_, err := uc.Install(context.Background(), rollingRow, nil)

	require.ErrorIs(t, err, boom)
	assert.False(t, began)
}

func TestRuntimeInstall_NoDeps_Success(
	t *testing.T,
) {
	beginCalled := false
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
		BeginInstallFn: func(_ context.Context, _ domainRuntime.RunOrder) error {
			beginCalled = true
			return nil
		},
	}
	uc := newUC(a, rt, g)
	if _, err := uc.Install(context.Background(), "test/arrow@v1", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !beginCalled {
		t.Fatal("expected BeginInstall to be called")
	}
}

func TestRuntimeInstall_DepAlreadyInstalled(
	t *testing.T,
) {
	mainNs := domain.Namespace("test/main@v1")
	depNs := domain.Namespace("test/dep@v1")
	beginCalled := false

	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
		GetFn:    func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) { return &domain.Arrow{}, nil },
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, ns domain.Namespace) (models.Plan, error) {
			if ns == mainNs {
				return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
			}
			return models.Plan{}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == depNs {
				return domain.ArrowStateReady, nil
			}
			return domain.ArrowStateAbsent, nil
		},
		BeginInstallFn: func(_ context.Context, order domainRuntime.RunOrder) error {
			ns := order.Namespace
			if ns == mainNs {
				beginCalled = true
			}
			return nil
		},
	}
	uc := newUC(a, rt, g)
	if _, err := uc.Install(context.Background(), mainNs, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !beginCalled {
		t.Fatal("expected main BeginInstall to be called")
	}
}

func TestRuntimeInstall_DepExistsError_ReturnsError(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	mainNs := domain.Namespace("test/main@v1")
	depErr := errors.New("dep check error")

	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, ns domain.Namespace) (bool, error) {
			if ns == mainNs {
				return true, nil
			}
			return false, depErr
		},
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) { return &domain.Arrow{}, nil },
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	uc := newUC(a, &mocks.MockRuntime{}, g)
	if _, err := uc.Install(context.Background(), mainNs, nil); !errors.Is(err, depErr) {
		t.Fatalf("expected dep check error, got %v", err)
	}
}

func TestRuntimeInstall_AddDependencyError_ReturnsError(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	mainNs := domain.Namespace("test/main@v1")
	resolveErr := errors.New("resolve error")

	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, ns domain.Namespace) (bool, error) {
			return ns == mainNs, nil
		},
		AddDependencyFn: func(context.Context, domain.Namespace) (domain.Namespace, error) {
			return "", resolveErr
		},
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	beginCalled := false
	rt := &mocks.MockRuntime{
		BeginInstallFn: func(context.Context, domainRuntime.RunOrder) error {
			beginCalled = true
			return nil
		},
	}
	uc := newUC(a, rt, g)
	_, err := uc.Install(context.Background(), mainNs, nil)
	require.ErrorIs(t, err, resolveErr)
	assert.False(t, beginCalled, "nothing installs when a dependency cannot be catalogued")
}

func TestRuntimeInstall_DependencyIdentity_UsedForBeginInstall(
	t *testing.T,
) {
	testCases := []identityCase{
		{
			name:         "bare declaration takes the identity it is added as",
			declared:     "github.com/rabbytesoftware/quiver.essentials/appimage-runtime",
			identity:     "github.com/rabbytesoftware/quiver.essentials/appimage-runtime@stable",
			wantAddedFor: []domain.Namespace{"github.com/rabbytesoftware/quiver.essentials/appimage-runtime"},
		},
		{
			name:         "a selector not catalogued yet is added as itself",
			declared:     "github.com/user/dep@v1.*",
			identity:     "github.com/user/dep@v1.*",
			wantAddedFor: []domain.Namespace{"github.com/user/dep@v1.*"},
		},
		{
			name:       "a catalogued selector is its own identity",
			declared:   "github.com/user/dep@v1.*",
			catalogued: true,
			identity:   "github.com/user/dep@v1.*",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkIdentity(t, tc) })
	}
}

func TestRuntimeInstall_InstallOneDepError_ReturnsError(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	mainNs := domain.Namespace("test/main@v1")
	listenErr := errors.New("listen error")

	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
		GetFn:    func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) { return &domain.Arrow{}, nil },
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	rt := &mocks.MockRuntime{
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return nil, nil, listenErr
		},
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
	}
	uc := newUC(a, rt, g)
	if _, err := uc.Install(context.Background(), mainNs, nil); err == nil {
		t.Fatal("expected error from installOneDep")
	}
}

func TestRuntimeInstall_OutdatedRow_InstallsItsOwnIdentity(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/char2cs/crowbar@nightly")
	ahead := &domain.Available{Ref: "nightly", Commit: "c2"}
	var begunOn domain.Namespace
	var advancedTo []domain.Available

	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns, Available: ahead}, nil
		},
		CheckAvailableFn: func(context.Context, domain.Namespace) (*domain.Available, error) { return ahead, nil },
		AdvanceFn: func(_ context.Context, advanced domain.Namespace, target domain.Available, _ *manifest.Fetched) error {
			assert.Equal(t, ns, advanced)
			advancedTo = append(advancedTo, target)
			return nil
		},
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) { return nil, nil },
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
		BeginInstallFn: func(_ context.Context, order domainRuntime.RunOrder) error {
			got := order.Namespace
			begunOn = got
			return nil
		},
	}
	uc := newUC(a, rt, g)

	started, err := uc.Install(context.Background(), ns, nil)

	require.NoError(t, err)
	assert.True(t, started)
	assert.Equal(t, ns, begunOn)
	assert.Equal(t, []domain.Available{{Ref: "nightly", Commit: "c2"}}, advancedTo)
}

func TestRuntimeInstall_RuntimeFailures(
	t *testing.T,
) {
	boom := errors.New("boom")

	testCases := []runtimeFailureCase{
		{name: "state cannot be read", stateErr: boom},
		{name: "install cannot begin", beginErr: boom},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkRuntimeFailure(t, tc, boom) })
	}
}

type identityCase struct {
	name         string
	declared     domain.Namespace
	catalogued   bool
	identity     domain.Namespace
	wantAddedFor []domain.Namespace
}

func checkIdentity(
	t *testing.T,
	tc identityCase,
) {
	mainNs := domain.Namespace("test/main@v1")
	var beganOn domain.Namespace
	var addedFor []domain.Namespace

	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, ns domain.Namespace) (bool, error) {
			return ns == mainNs || (tc.catalogued && ns == tc.declared), nil
		},
		AddDependencyFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
			addedFor = append(addedFor, ns)
			return tc.identity, nil
		},
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: tc.declared, Type: domain.ToolDep}}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
		BeginInstallFn: func(_ context.Context, order domainRuntime.RunOrder) error {
			ns := order.Namespace
			if ns != mainNs {
				beganOn = ns
			}
			return nil
		},
		ListenEndedFn: endedWith(domainRuntime.ExecutionOutcomeSuccess),
	}
	uc := newUC(a, rt, g)

	_, err := uc.Install(context.Background(), mainNs, nil)
	require.NoError(t, err)
	assert.Equal(t, tc.identity, beganOn)
	assert.Equal(t, tc.wantAddedFor, addedFor)
}

type runtimeFailureCase struct {
	name     string
	stateErr error
	beginErr error
}

func checkRuntimeFailure(
	t *testing.T,
	tc runtimeFailureCase,
	boom error,
) {
	ns := domain.Namespace("github.com/user/app@stable")
	a := &mocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, got domain.Namespace) (domain.Namespace, error) { return got, nil },
		ExistsFn:            func(context.Context, domain.Namespace) (bool, error) { return true, nil },
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, tc.stateErr
		},
		BeginInstallFn: func(context.Context, domainRuntime.RunOrder) error { return tc.beginErr },
	}

	_, err := newUC(a, rt, &mocks.MockGraph{}).Install(context.Background(), ns, nil)

	require.ErrorIs(t, err, boom)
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

	err := l.installation().CarryOut(t.Context(), installJob())

	code, sentence, detail := apperrors.Describe(err)
	assert.Equal(t, apperrors.CodeProgramLeft, code)
	assert.Contains(t, sentence, "process 5000")
	assert.Equal(t, map[string]any{"namespace": knownDep.String(), "pid": 5000}, detail)
}
