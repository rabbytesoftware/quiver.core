package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRuntimeStop_DelegatesToRuntime(
	t *testing.T,
) {
	called := false
	rt := &mocks.MockRuntime{
		BeginStopFn: func(_ context.Context, _ domain.Namespace) error {
			called = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.Stop(context.Background(), "test/arrow@v1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("expected runtime.BeginStop to be called")
	}
}

func TestRuntimeOnEnded_NilLastReturn_NoOp(
	t *testing.T,
) {
	stopCalled := false
	rt := &mocks.MockRuntime{
		BeginStopFn: func(_ context.Context, _ domain.Namespace) error {
			stopCalled = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{Ref: "test/arrow@v1"})
	if stopCalled {
		t.Fatal("expected no side effects for nil LastReturn")
	}
}

func TestRuntimeOnEnded_MethodInstall_NoOp(
	t *testing.T,
) {
	stopCalled := false
	rt := &mocks.MockRuntime{
		BeginStopFn: func(_ context.Context, _ domain.Namespace) error {
			stopCalled = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/arrow@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodInstall},
	})
	if stopCalled {
		t.Fatal("expected no Stop call for MethodInstall")
	}
}

func TestRuntimeOnUninstallEnded_DepAbsent_NoAction(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	stopCalled := false

	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
		BeginStopFn: func(_ context.Context, _ domain.Namespace) error {
			stopCalled = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})
	if stopCalled {
		t.Fatal("expected no Stop for absent dep")
	}
}

func TestRuntimeOnUninstallEnded_DepRunning_Stops(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	stopCalled := false

	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == depNs {
				return domain.ArrowStateRunning, nil
			}
			return domain.ArrowStateAbsent, nil
		},
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			if ns == depNs {
				stopCalled = true
			}
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{UserInstalled: false}, nil
		},
	}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})
	if !stopCalled {
		t.Fatal("expected Stop to be called for running dep")
	}
}

func TestRuntimeOnUninstallEnded_DepReady_Uninstalls(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	beginCalled := false

	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == depNs {
				return domain.ArrowStateReady, nil
			}
			return domain.ArrowStateAbsent, nil
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			if ns == depNs {
				beginCalled = true
			}
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{UserInstalled: false}, nil
		},
	}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})
	if !beginCalled {
		t.Fatal("expected BeginUninstall for ready dep")
	}
}

func TestRuntimeOnUninstallEnded_DepOutdated_Uninstalls(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	beginCalled := false

	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == depNs {
				return domain.ArrowStateOutdated, nil
			}
			return domain.ArrowStateAbsent, nil
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			if ns == depNs {
				beginCalled = true
			}
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{UserInstalled: false}, nil
		},
	}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})
	if !beginCalled {
		t.Fatal("expected BeginUninstall for outdated dep")
	}
}

func TestRuntimeOnUninstallEnded_DepHasOtherRunningParent_NoAction(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	otherParent := domain.Namespace("test/other@v1")
	stopCalled := false

	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ServiceDep}}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			switch ns {
			case depNs, otherParent:
				return domain.ArrowStateRunning, nil
			}
			return domain.ArrowStateAbsent, nil
		},
		BeginStopFn: func(_ context.Context, _ domain.Namespace) error {
			stopCalled = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{MockLibrary: neededBy(otherParent, depNs)}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})
	if stopCalled {
		t.Fatal("expected no Stop when dep still has other running parents")
	}
}

<<<<<<< HEAD
func TestRuntimeOnUninstallEnded_GetDependentsError_Continues(
=======
func TestMaybeAutoUninstallStopped_UserInstalled_NoOp(t *testing.T) {
	beginCalled := false
	a := &mocks.MockArrow{
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{UserInstalled: true}, nil
		},
	}
	rt := &mocks.MockRuntime{
		BeginUninstallFn: func(_ context.Context, _ domain.Namespace, _ map[string]string) error {
			beginCalled = true
			return nil
		},
	}
	newUC(a, rt, &mocks.MockGraph{}).maybeAutoUninstallStopped(context.Background(), "test/arrow@v1")
	if beginCalled {
		t.Fatal("expected no uninstall for user-installed arrow")
	}
}

func TestMaybeAutoUninstallStopped_GetArrowNil_NoOp(t *testing.T) {
	beginCalled := false
	a := &mocks.MockArrow{
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) { return nil, nil },
	}
	rt := &mocks.MockRuntime{
		BeginUninstallFn: func(_ context.Context, _ domain.Namespace, _ map[string]string) error {
			beginCalled = true
			return nil
		},
	}
	newUC(a, rt, &mocks.MockGraph{}).maybeAutoUninstallStopped(context.Background(), "test/arrow@v1")
	if beginCalled {
		t.Fatal("expected no uninstall when arrow not found")
	}
}

func TestMaybeAutoUninstallStopped_ParentsStillRunning_NoOp(
	t *testing.T,
) {
	parentNs := domain.Namespace("test/parent@v1")
	beginCalled := false

	a := &mocks.MockArrow{
		MockLibrary: neededBy(parentNs, "test/arrow@v1"),
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: "test/arrow@v1"}, nil
		},
	}
	g := &mocks.MockGraph{}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == parentNs {
				return domain.ArrowStateRunning, nil
			}
			return domain.ArrowStateAbsent, nil
		},
		BeginUninstallFn: func(_ context.Context, _ domain.Namespace, _ map[string]string) error {
			beginCalled = true
			return nil
		},
	}
	newUC(a, rt, g).maybeAutoUninstallStopped(context.Background(), "test/arrow@v1")
	if beginCalled {
		t.Fatal("expected no uninstall when parents still running")
	}
}

func TestMaybeAutoUninstallStopped_NoRunningParents_Uninstalls(
	t *testing.T,
) {
	beginCalled := false
	a := &mocks.MockArrow{
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{UserInstalled: false}, nil
		},
	}
	g := &mocks.MockGraph{}
	rt := &mocks.MockRuntime{
		BeginUninstallFn: func(_ context.Context, _ domain.Namespace, _ map[string]string) error {
			beginCalled = true
			return nil
		},
	}
	newUC(a, rt, g).maybeAutoUninstallStopped(context.Background(), "test/arrow@v1")
	if !beginCalled {
		t.Fatal("expected BeginUninstall to be called")
	}
}

func TestRuntimeInstall_DepExistsError_ReturnsError(t *testing.T) {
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

type identityCase struct {
	name         string
	declared     domain.Namespace
	catalogued   bool
	identity     domain.Namespace
	wantAddedFor []domain.Namespace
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

func endedWith(
	outcome domainRuntime.ExecutionOutcome,
) func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	return func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		ch := make(chan domainRuntime.ArrowRuntime, 1)
		ch <- domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{Method: domain.MethodInstall, Outcome: outcome}}
		return ch, func() {}, nil
	}
}

func TestRuntimeInstall_InstallOneDepError_ReturnsError(t *testing.T) {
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

func TestInstallOneDep_ListenEndedError_ReturnsError(t *testing.T) {
	listenErr := errors.New("listen error")
	rt := &mocks.MockRuntime{
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return nil, nil, listenErr
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.installOneDep(context.Background(), "test/dep@v1"); !errors.Is(err, listenErr) {
		t.Fatalf("expected listen error, got %v", err)
	}
}

func TestRuntimeSyncDeps_GetRuntimeError_ReturnsError(t *testing.T) {
	getRtErr := errors.New("get runtime error")
	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return nil, getRtErr
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.syncDeps(context.Background(), "test/arrow@v1"); !errors.Is(err, getRtErr) {
		t.Fatalf("expected getRtErr, got %v", err)
	}
}

func TestRuntimeOnUninstallEnded_ALibraryThatCannotBeRead_Continues(
>>>>>>> 0bde1c23
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	stopCalled := false

	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == depNs {
				return domain.ArrowStateRunning, nil
			}
			return domain.ArrowStateAbsent, nil
		},
		BeginStopFn: func(_ context.Context, _ domain.Namespace) error {
			stopCalled = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{MockLibrary: mocks.MockLibrary{ListFn: unreadableLibrary}}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})
	if stopCalled {
<<<<<<< HEAD
		t.Fatal("expected no Stop when GetDependents fails")
=======
		t.Fatal("expected no Stop when the library can't be read")
	}
}

func TestRuntimeSyncDeps_RuntimeNil_StateViolation(t *testing.T) {
	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return nil, nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.syncDeps(context.Background(), "test/arrow@v1"); !errors.Is(err, apperrors.ErrStateViolation) {
		t.Fatalf("expected ErrStateViolation, got %v", err)
	}
}

func TestRuntimeSyncDeps_NoPendingSync_Clears(t *testing.T) {
	ns := domain.Namespace("test/arrow@v1")

	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{
				Ref:            ns,
				State:          domain.ArrowStateOutdated,
				PendingDepSync: nil,
			}, nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.syncDeps(context.Background(), ns); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRuntimeSyncDeps_WithAddedDep_AlreadyExists(t *testing.T) {
	ns := domain.Namespace("test/arrow@v1")
	depNs := domain.Namespace("test/dep@v1")

	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{
				Ref:   ns,
				State: domain.ArrowStateOutdated,
				PendingDepSync: &domainRuntime.DepSyncInfo{
					AddedDeps: []domain.Namespace{depNs},
				},
			}, nil
		},
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == depNs {
				return domain.ArrowStateReady, nil
			}
			return domain.ArrowStateAbsent, nil
		},
	}
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
	}
	uc := newUC(a, rt, g)
	if err := uc.syncDeps(context.Background(), ns); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInstallOneDep_GetStateError_ReturnsError(t *testing.T) {
	stateErr := errors.New("state error")
	rt := &mocks.MockRuntime{
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return make(chan domainRuntime.ArrowRuntime, 1), func() {}, nil
		},
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return "", stateErr
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.installOneDep(context.Background(), "test/dep@v1"); !errors.Is(err, stateErr) {
		t.Fatalf("expected stateErr, got %v", err)
	}
}

func TestInstallOneDep_BeginExecutionNonStateViolation_ReturnsError(
	t *testing.T,
) {
	beErr := errors.New("begin execution error")
	rt := &mocks.MockRuntime{
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return make(chan domainRuntime.ArrowRuntime, 1), func() {}, nil
		},
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
		BeginInstallFn: func(_ context.Context, _ domainRuntime.RunOrder) error {
			return beErr
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.installOneDep(context.Background(), "test/dep@v1"); !errors.Is(err, beErr) {
		t.Fatalf("expected beErr, got %v", err)
	}
}

func TestRuntimeUninstall_HasDependentsError_ReturnsError(t *testing.T) {
	depsErr := errors.New("deps error")
	g := &mocks.MockGraph{
		HasDependentsFn: func(_ context.Context, _, _ domain.Namespace) (bool, error) {
			return false, depsErr
		},
	}
	uc := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, g)
	if err := uc.Uninstall(context.Background(), "test/arrow@v1", nil); !errors.Is(err, depsErr) {
		t.Fatalf("expected depsErr, got %v", err)
	}
}

func TestRuntimeSyncDeps_AddedDep_ExistsError_ReturnsError(t *testing.T) {
	existsErr := errors.New("exists error")
	ns := domain.Namespace("test/arrow@v1")
	depNs := domain.Namespace("test/dep@v1")
	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{
				Ref:   ns,
				State: domain.ArrowStateOutdated,
				PendingDepSync: &domainRuntime.DepSyncInfo{
					AddedDeps: []domain.Namespace{depNs},
				},
			}, nil
		},
	}
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return false, existsErr },
	}
	uc := newUC(a, rt, &mocks.MockGraph{})
	if err := uc.syncDeps(context.Background(), ns); !errors.Is(err, existsErr) {
		t.Fatalf("expected existsErr, got %v", err)
	}
}

func TestRuntimeSyncDeps_AddedDep_AddDependencyError_ReturnsError(t *testing.T) {
	resolveErr := errors.New("resolve error")
	ns := domain.Namespace("test/arrow@v1")
	depNs := domain.Namespace("test/dep@v1")
	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{
				Ref:   ns,
				State: domain.ArrowStateOutdated,
				PendingDepSync: &domainRuntime.DepSyncInfo{
					AddedDeps: []domain.Namespace{depNs},
				},
			}, nil
		},
	}
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return false, nil },
		AddDependencyFn: func(context.Context, domain.Namespace) (domain.Namespace, error) {
			return "", resolveErr
		},
	}
	uc := newUC(a, rt, &mocks.MockGraph{})
	if err := uc.syncDeps(context.Background(), ns); !errors.Is(err, resolveErr) {
		t.Fatalf("expected resolveErr, got %v", err)
	}
}

func TestRuntimeSyncDeps_AddedDep_InstallOneDepError_ReturnsError(t *testing.T) {
	listenErr := errors.New("listen error")
	ns := domain.Namespace("test/arrow@v1")
	depNs := domain.Namespace("test/dep@v1")
	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, _ domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{
				Ref:   ns,
				State: domain.ArrowStateOutdated,
				PendingDepSync: &domainRuntime.DepSyncInfo{
					AddedDeps: []domain.Namespace{depNs},
				},
			}, nil
		},
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return nil, nil, listenErr
		},
	}
	a := &mocks.MockArrow{
		ExistsFn: func(_ context.Context, _ domain.Namespace) (bool, error) { return true, nil },
	}
	uc := newUC(a, rt, &mocks.MockGraph{})
	if err := uc.syncDeps(context.Background(), ns); !errors.Is(err, listenErr) {
		t.Fatalf("expected listenErr, got %v", err)
	}
}

func TestMaybeAutoUninstallStopped_GetDependentsError_NoOp(t *testing.T) {
	ns := domain.Namespace("test/dep@v1")
	beginCalled := false
	g := &mocks.MockGraph{
		GetDependentsFn: func(_ context.Context, _ domain.Namespace) ([]domain.Namespace, error) {
			return nil, errors.New("get dependents error")
		},
	}
	rt := &mocks.MockRuntime{
		BeginExecutionFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) error {
			beginCalled = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{
		GetFn: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns, UserInstalled: false}, nil
		},
	}, rt, g)
	uc.maybeAutoUninstallStopped(context.Background(), ns)
	if beginCalled {
		t.Fatal("expected no BeginExecution when GetDependents fails")
>>>>>>> 0bde1c23
	}
}

func TestRuntimeOnUninstallEnded_GraphResolveError_NoOp(
	t *testing.T,
) {
	stopCalled := false
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return nil, errors.New("resolve error")
		},
	}
	rt := &mocks.MockRuntime{
		BeginStopFn: func(_ context.Context, _ domain.Namespace) error { stopCalled = true; return nil },
	}
	uc := newUC(&mocks.MockArrow{}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})
	if stopCalled {
		t.Fatal("expected no Stop when Resolve fails")
	}
}

func TestRuntimeOnUninstallEnded_GetStateError_Skips(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	stopCalled := false
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
		GetDependentsFn: func(_ context.Context, _ domain.Namespace) ([]domain.Namespace, error) { return nil, nil },
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return "", errors.New("state error")
		},
		BeginStopFn: func(_ context.Context, _ domain.Namespace) error { stopCalled = true; return nil },
	}
	uc := newUC(&mocks.MockArrow{}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})
	if stopCalled {
		t.Fatal("expected no Stop when GetState fails")
	}
}

func TestRuntimeStop_ResolvesBareNamespace(
	t *testing.T,
) {
	bare := domain.Namespace("github.com/user/app")
	versioned := domain.Namespace("github.com/user/app@main")

	var stoppedOn domain.Namespace

	a := &mocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, _ domain.Namespace) (domain.Namespace, error) {
			return versioned, nil
		},
	}
	rt := &mocks.MockRuntime{
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			stoppedOn = ns
			return nil
		},
	}
	uc := newUC(a, rt, &mocks.MockGraph{})

	require.NoError(t, uc.Stop(context.Background(), bare))
	assert.Equal(t, versioned, stoppedOn)
}

type stopCase struct {
	name      string
	state     domain.ArrowState
	stateErr  error
	listenErr error
	stopErr   error
	cancel    bool
	wantStop  bool
	wantErr   error
}

func (c stopCase) runtime(
	stop func(),
) *mocks.MockRuntime {
	ended := make(chan domainRuntime.ArrowRuntime, 1)
	if !c.cancel {
		ended <- domainRuntime.ArrowRuntime{}
	}
	return &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return c.state, c.stateErr },
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return ended, func() {}, c.listenErr
		},
		BeginStopFn: func(context.Context, domain.Namespace) error {
			stop()
			return c.stopErr
		},
	}
}

func (c stopCase) check(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := false
	stop := func() {
		stopped = true
		if c.cancel {
			cancel()
		}
	}

	err := newUC(&mocks.MockArrow{}, c.runtime(stop), &mocks.MockGraph{}).deps.StopIfRunning(ctx, rollingRow)

	require.ErrorIs(t, err, c.wantErr)
	assert.Equal(t, c.wantStop, stopped)
}

func TestStopIfRunning(
	t *testing.T,
) {
	boom := errors.New("boom")
	testCases := []stopCase{
		{name: "idle is left alone", state: domain.ArrowStateReady},
		{name: "running is stopped and awaited", state: domain.ArrowStateRunning, wantStop: true},
		{name: "state cannot be read", stateErr: boom, wantErr: boom},
		{name: "cannot listen", state: domain.ArrowStateRunning, listenErr: boom, wantErr: boom},
		{name: "stop is rejected", state: domain.ArrowStateRunning, stopErr: boom, wantStop: true, wantErr: boom},
		{name: "caller gives up", state: domain.ArrowStateRunning, cancel: true, wantStop: true, wantErr: context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, tc.check)
	}
}

func stopEndingAs(
	before domain.ArrowState,
	after domain.ArrowState,
) *mocks.MockRuntime {
	told := make(chan domainRuntime.ArrowRuntime, 1)
	told <- domainRuntime.ArrowRuntime{State: after}
	return &mocks.MockRuntime{
		GetStateFn: func(
			context.Context,
			domain.Namespace,
		) (domain.ArrowState, error) {
			return before, nil
		},
		ListenEndedFn: func(
			context.Context,
			domain.Namespace,
		) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return told, func() {}, nil
		},
	}
}

func TestStopIfRunning_SaysWhetherTheProgramGoesOn(
	t *testing.T,
) {
	tests := map[string]struct {
		before domain.ArrowState
		after  domain.ArrowState
		want   error
	}{
		"it is stopped":                 {domain.ArrowStateRunning, domain.ArrowStateReady, nil},
		"it goes on":                    {domain.ArrowStateRunning, domain.ArrowStateRunning, apperrors.ErrStateViolation},
		"nobody knows whose it is":      {domain.ArrowStateRunning, domain.ArrowStateDetached, apperrors.ErrStateViolation},
		"it was detached and is still":  {domain.ArrowStateDetached, domain.ArrowStateDetached, apperrors.ErrStateViolation},
		"it was detached and has ended": {domain.ArrowStateDetached, domain.ArrowStateReady, nil},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			err := newUC(&mocks.MockArrow{}, stopEndingAs(tc.before, tc.after), &mocks.MockGraph{}).deps.StopIfRunning(t.Context(), rollingRow)

			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestRuntimeVerbs_UnresolvedNamespace_BeginNothing(
	t *testing.T,
) {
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

func TestRuntimeOnEnded_Update_HandsOverToTheSettling(
	t *testing.T,
) {
	uc := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})
	ended := domainRuntime.ArrowRuntime{
		Ref:        rollingRow,
		LastReturn: &domainRuntime.Return{Method: domain.MethodUpdate, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	}

	uc.onRuntimeEnded(context.Background(), ended)

	assert.Equal(t, []domainRuntime.ArrowRuntime{ended}, uc.updatesEnded)
}

type uninstallRecord struct {
	begun []domain.Namespace
}

func (u *uninstallRecord) begin(
	_ context.Context,
	ns domain.Namespace,
	_ map[string]string,
) error {
	u.begun = append(u.begun, ns)
	return nil
}

func parentOfOne(
	needed bool,
) *mocks.MockGraph {
	g := &mocks.MockGraph{}
	g.HasDependentsFn = func(context.Context, domain.Namespace, domain.Namespace) (bool, error) { return needed, nil }
	g.ExtensionsOfFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
		return []domain.Namespace{"github.com/acme/maps@stable"}, nil
	}
	return g
}

func isReady(
	context.Context,
	domain.Namespace,
) (domain.ArrowState, error) {
	return domain.ArrowStateReady, nil
}

func TestUninstall_AParentThatStaysKeepsItsExtensions(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		needed  bool
		prepare error
		want    error
	}{
		{"it is needed", true, nil, apperrors.ErrDependentsExist},
		{"it runs", false, apperrors.NewStateViolation("uninstall", "running"), apperrors.ErrStateViolation},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			uninstalls := &uninstallRecord{}
			rt := &mocks.MockRuntime{BeginUninstallFn: uninstalls.begin, GetStateFn: isReady, PrepareFn: refusingWith(tc.prepare)}
			h := newUC(&mocks.MockArrow{}, rt, parentOfOne(tc.needed))

			err := h.Uninstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, uninstalls.begun)
			assert.Empty(t, h.withdrawn)
		})
	}
}
