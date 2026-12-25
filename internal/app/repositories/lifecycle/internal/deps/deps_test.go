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

func TestRuntimeOnUninstallEnded_ALibraryThatCannotBeRead_Continues(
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
		t.Fatal("expected no Stop when the library can't be read")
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
	dependents ...domain.Namespace,
) *mocks.MockGraph {
	g := &mocks.MockGraph{}
	g.GetDependentsFn = func(context.Context, domain.Namespace) ([]domain.Namespace, error) { return dependents, nil }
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
		needed  []domain.Namespace
		prepare error
		want    error
	}{
		{"it is needed", []domain.Namespace{stableRow}, nil, apperrors.ErrDependentsExist},
		{"it runs", nil, apperrors.NewStateViolation("uninstall", "running"), apperrors.ErrStateViolation},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			uninstalls := &uninstallRecord{}
			rt := &mocks.MockRuntime{BeginUninstallFn: uninstalls.begin, GetStateFn: isReady, PrepareFn: refusingWith(tc.prepare)}
			h := newUC(&mocks.MockArrow{}, rt, parentOfOne(tc.needed...))

			err := h.Uninstall(t.Context(), rollingRow, nil)

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, uninstalls.begun)
			assert.Empty(t, h.withdrawn)
		})
	}
}

func refusingWith(
	refused error,
) func(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return func(context.Context, domainRuntime.RunOrder) error { return refused }
}
