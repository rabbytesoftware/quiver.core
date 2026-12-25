package installation

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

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

	err := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).installOneDep(context.Background(), downloadjob.Job{}, "github.com/user/dep@stable")

	require.ErrorIs(t, err, tc.wantErr)
	assert.False(t, began)
}

func TestInstallOneDep_ReadyDep_NoWait(
	t *testing.T,
) {
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateReady, nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.installOneDep(context.Background(), downloadjob.Job{}, "test/dep@v1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInstallOneDep_WaitsForSuccess(
	t *testing.T,
) {
	result := domainRuntime.ArrowRuntime{
		LastReturn: &domainRuntime.Return{
			Method:  domain.MethodInstall,
			Outcome: domainRuntime.ExecutionOutcomeSuccess,
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ch := make(chan domainRuntime.ArrowRuntime, 1)
			ch <- result
			return ch, func() {}, nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.installOneDep(context.Background(), downloadjob.Job{}, "test/dep@v1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInstallOneDep_WaitsForFailure(
	t *testing.T,
) {
	result := domainRuntime.ArrowRuntime{
		LastReturn: &domainRuntime.Return{
			Method:  domain.MethodInstall,
			Outcome: domainRuntime.ExecutionOutcomeFailed,
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateAbsent, nil
		},
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ch := make(chan domainRuntime.ArrowRuntime, 1)
			ch <- result
			return ch, func() {}, nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.installOneDep(context.Background(), downloadjob.Job{}, "test/dep@v1"); err == nil {
		t.Fatal("expected error for failed install")
	}
}

func TestInstallOneDep_ContextCancelled(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(context.Background())
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, _ domain.Namespace) (domain.ArrowState, error) {
			cancel()
			return domain.ArrowStateAbsent, nil
		},
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return make(chan domainRuntime.ArrowRuntime), func() {}, nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.installOneDep(ctx, downloadjob.Job{}, "test/dep@v1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestInstallOneDep_ListenEndedError_ReturnsError(
	t *testing.T,
) {
	listenErr := errors.New("listen error")
	rt := &mocks.MockRuntime{
		ListenEndedFn: func(_ context.Context, _ domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return nil, nil, listenErr
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	if err := uc.installOneDep(context.Background(), downloadjob.Job{}, "test/dep@v1"); !errors.Is(err, listenErr) {
		t.Fatalf("expected listen error, got %v", err)
	}
}

func TestInstallOneDep_GetStateError_ReturnsError(
	t *testing.T,
) {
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
	if err := uc.installOneDep(context.Background(), downloadjob.Job{}, "test/dep@v1"); !errors.Is(err, stateErr) {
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
	if err := uc.installOneDep(context.Background(), downloadjob.Job{}, "test/dep@v1"); !errors.Is(err, beErr) {
		t.Fatalf("expected beErr, got %v", err)
	}
}

func TestInstallAwaited_AnotherJobInstallsIt(
	t *testing.T,
) {
	l := newLibrary()
	ended := make(chan domainRuntime.ArrowRuntime, 1)
	ended <- domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{Method: domain.MethodInstall, JobID: "job-2", Outcome: domainRuntime.ExecutionOutcomeSuccess}}
	l.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return ended, func() {}, nil
	}
	l.runtime.BeginInstallFn = func(context.Context, domainRuntime.RunOrder) error { return apperrors.ErrStateViolation }
	l.runtime.GetRuntimeFn = func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{State: domain.ArrowStateInstalling, Execution: &domainRuntime.Execution{JobID: "job-2"}}, nil
	}

	assert.NoError(t, l.installAwaited(t, domainRuntime.RunOrder{Namespace: knownDep, JobID: "job-1"}))
	assert.Empty(t, ended)
}

func TestInstallAwaited_ItsEndCannotBeHeard(
	t *testing.T,
) {
	l := newLibrary()
	l.runtime.ListenEndedFn = func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return nil, nil, assert.AnError
	}

	assert.ErrorIs(t, l.installAwaited(t, domainRuntime.RunOrder{Namespace: knownDep}), assert.AnError)
}

func TestCarryOut_WhatItNeedsIsHeldByNow_ListsNothing(
	t *testing.T,
) {
	l := newLibrary()
	i := l.installation()
	i.entrance = shutGate{}
	l.arrow.AddDependencyFn = func(context.Context, domain.Namespace) (domain.Namespace, error) {
		t.Error("a row was written")
		return "", nil
	}

	assert.ErrorIs(t, i.CarryOut(t.Context(), installJob()), apperrors.ErrStateViolation)
}

func TestInstallAwaited_WhatTheLastCoreLeftHasEnded_InstallsItAnew(
	t *testing.T,
) {
	l := newLibrary()
	l.runtime.GetRuntimeFn = func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{Ref: knownDep, State: domain.ArrowStateInstalling, Execution: &domainRuntime.Execution{JobID: "job-0"}}, nil
	}
	ended := make(chan domainRuntime.ArrowRuntime, 2)
	ended <- domainRuntime.ArrowRuntime{Ref: knownDep, State: domain.ArrowStateAbsent}
	ended <- domainRuntime.ArrowRuntime{Ref: knownDep, State: domain.ArrowStateReady, LastReturn: &domainRuntime.Return{
		Method: domain.MethodInstall, JobID: installJob().ID, Outcome: domainRuntime.ExecutionOutcomeSuccess,
	}}
	l.runtime.ListenEndedFn = func(
		context.Context,
		domain.Namespace,
	) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		return ended, func() {}, nil
	}
	refusals, begun := []error{apperrors.ErrStateViolation, nil}, []domain.Namespace{}
	l.runtime.BeginInstallFn = func(
		_ context.Context,
		wanted domainRuntime.RunOrder,
	) error {
		refused := refusals[0]
		refusals, begun = refusals[1:], append(begun, wanted.Namespace)
		return refused
	}

	require.NoError(t, l.installAwaited(t, order.For(installJob(), knownDep, nil)))

	assert.Equal(t, []domain.Namespace{knownDep, knownDep}, begun)
}

func (l *library) installAwaited(
	t *testing.T,
	wanted domainRuntime.RunOrder,
) error {
	t.Helper()
	i := l.installation()
	return i.installAwaited(t.Context(), wanted, i.openAsDependency)
}
