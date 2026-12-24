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

func TestRuntimeUninstall_SuccessWhenNoDependents(
	t *testing.T,
) {
	beginCalled := false
	g := &mocks.MockGraph{}
	rt := &mocks.MockRuntime{
		BeginUninstallFn: func(_ context.Context, _ domain.Namespace, _ map[string]string) error {
			beginCalled = true
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, g)

	err := uc.Uninstall(context.Background(), "test/arrow@v1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !beginCalled {
		t.Fatal("expected BeginUninstall to be called")
	}
}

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
		GetDependentsFn: func(_ context.Context, _ domain.Namespace) ([]domain.Namespace, error) {
			return nil, nil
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
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall},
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
		GetDependentsFn: func(_ context.Context, _ domain.Namespace) ([]domain.Namespace, error) {
			return nil, nil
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
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall},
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
		GetDependentsFn: func(_ context.Context, _ domain.Namespace) ([]domain.Namespace, error) {
			return nil, nil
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
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall},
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
		GetDependentsFn: func(_ context.Context, _ domain.Namespace) ([]domain.Namespace, error) {
			return nil, nil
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
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall},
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
		GetDependentsFn: func(_ context.Context, _ domain.Namespace) ([]domain.Namespace, error) {
			return []domain.Namespace{otherParent}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			switch ns {
			case depNs:
				return domain.ArrowStateRunning, nil
			case otherParent:
				return domain.ArrowStateRunning, nil // still running
			}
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
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall},
	})
	if stopCalled {
		t.Fatal("expected no Stop when dep still has other running parents")
	}
}

func TestRuntimeOnUninstallEnded_GetDependentsError_Continues(
	t *testing.T,
) {
	depNs := domain.Namespace("test/dep@v1")
	stopCalled := false

	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, _ domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: depNs, Type: domain.ToolDep}}, nil
		},
		GetDependentsFn: func(_ context.Context, _ domain.Namespace) ([]domain.Namespace, error) {
			return nil, errors.New("db error")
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
	uc := newUC(&mocks.MockArrow{}, rt, g)
	uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall},
	})
	if stopCalled {
		t.Fatal("expected no Stop when GetDependents fails")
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
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall},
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
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall},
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

func TestStopIfRunning(
	t *testing.T,
) {
	boom := errors.New("boom")

	testCases := []struct {
		name      string
		state     domain.ArrowState
		stateErr  error
		listenErr error
		stopErr   error
		cancel    bool
		wantStop  bool
		wantErr   error
	}{
		{name: "idle is left alone", state: domain.ArrowStateReady},
		{name: "running is stopped and awaited", state: domain.ArrowStateRunning, wantStop: true},
		{name: "state cannot be read", stateErr: boom, wantErr: boom},
		{name: "cannot listen", state: domain.ArrowStateRunning, listenErr: boom, wantErr: boom},
		{name: "stop is rejected", state: domain.ArrowStateRunning, stopErr: boom, wantStop: true, wantErr: boom},
		{name: "caller gives up", state: domain.ArrowStateRunning, cancel: true, wantStop: true, wantErr: context.Canceled},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stopped := false
			rt := &mocks.MockRuntime{
				GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
					return tc.state, tc.stateErr
				},
				ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
					ch := make(chan domainRuntime.ArrowRuntime, 1)
					if !tc.cancel {
						ch <- domainRuntime.ArrowRuntime{}
					}
					return ch, func() {}, tc.listenErr
				},
				BeginStopFn: func(context.Context, domain.Namespace) error {
					stopped = true
					if tc.cancel {
						cancel()
					}
					return tc.stopErr
				},
			}

			err := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).deps.StopIfRunning(ctx, rollingRow)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantStop, stopped)
		})
	}
}

func TestStopIfRunning_TheProgramGoesOn_SaysSo(
	t *testing.T,
) {
	told := make(chan domainRuntime.ArrowRuntime, 1)
	told <- domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning}
	rt := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateRunning, nil
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return told, func() {}, nil
		},
	}

	err := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).deps.StopIfRunning(t.Context(), rollingRow)

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestUninstall_NamesTheDependents(
	t *testing.T,
) {
	dependents := []domain.Namespace{"github.com/acme/site@stable", "github.com/acme/shop@stable"}
	g := &mocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return dependents, nil
		},
	}

	err := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, g).Uninstall(t.Context(), "test/arrow@v1", nil)

	require.ErrorIs(t, err, apperrors.ErrDependentsExist)
	var affected *apperrors.AffectedArrowsError
	require.ErrorAs(t, err, &affected)
	assert.Equal(t, map[string]any{
		"namespaces": []string{"github.com/acme/shop@stable", "github.com/acme/site@stable"},
	}, affected.Detail())
}

func TestUninstall_DependentsUnreadable(
	t *testing.T,
) {
	broken := errors.New("store error")
	g := &mocks.MockGraph{
		GetDependentsFn: func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
			return nil, broken
		},
	}

	err := newUC(&mocks.MockArrow{}, &mocks.MockRuntime{}, g).Uninstall(t.Context(), "test/arrow@v1", nil)

	assert.ErrorIs(t, err, broken)
	assert.NotErrorIs(t, err, apperrors.ErrDependentsExist)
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
