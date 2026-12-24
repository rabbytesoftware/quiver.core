package lifecycle_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	engineMocks "github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type slowRouter struct {
	*engineMocks.Netbridge
	isOpen  atomic.Bool
	answers chan struct{}
}

func newSlowRouter() *slowRouter {
	return &slowRouter{Netbridge: &engineMocks.Netbridge{}, answers: make(chan struct{})}
}

func (s *slowRouter) Expose(
	ctx context.Context,
	owner string,
	names []string,
) error {
	if len(names) > 0 {
		s.isOpen.Store(true)
		return s.Netbridge.Expose(ctx, owner, names)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.answers:
		s.isOpen.Store(false)
		return s.Netbridge.Expose(ctx, owner, names)
	}
}

func (s *slowRouter) Reserve(
	ctx context.Context,
	owner string,
	requests []netbridge.PortRequest,
) error {
	if s.isOpen.Load() && len(requests) > 0 {
		return &netbridge.PortTakenError{Name: requests[0].Name, Number: 25565}
	}
	return s.Netbridge.Reserve(ctx, owner, requests)
}

func serving(
	protocol netbridge.Protocol,
) *domain.Arrow {
	run := step.StepList{step.NewRunStep("run", "./server ${GAME_PORT}", false, "", true)}
	return &domain.Arrow{
		Namespace: row,
		Netbridge: []netbridge.PortDef{{Name: "GAME_PORT", Protocol: protocol, Default: 25565, Required: true}},
		Targets: map[domain.OS]domain.Target{domain.OSDarwinARM64: {
			Lifecycle: domain.TargetLifecycle{Install: run, Execute: run, Update: run},
		}},
	}
}

type server struct {
	*harness

	runtime runtime.Runtime
	catalog *mocks.MockArrow
	program *engineMocks.LiveExecution
	arrow   atomic.Pointer[domain.Arrow]
}

func servingBehind(
	t *testing.T,
	router runtime.Ports,
) *server {
	t.Helper()
	runtimes, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(asynxstore.New()).
		WithSnapshotStore(asynxstore.NewSnapshots()).
		Build()
	require.NoError(t, err)
	s := &server{program: engineMocks.NewLiveExecution()}
	s.arrow.Store(serving(netbridge.ProtocolTCP))
	s.runtime, err = runtime.New(
		s.current, s.current, runtimes, &engineMocks.Wizard{StartFn: s.run}, nil, router, nil,
		func(context.Context, domain.Namespace, time.Time) error { return nil },
		func(context.Context, domain.Namespace) error { return nil },
		func(context.Context, domain.Namespace, time.Time) error { return nil },
		func(context.Context, domain.Namespace) (bool, error) { return false, nil },
		func(context.Context) ([]models.ArrowView, error) { return nil, nil },
		domain.OSDarwinARM64,
		func(context.Context) ([]domain.Namespace, error) { return nil, nil },
		nil, &engineMocks.Transcript{}, nil,
		func(context.Context, domain.Namespace, *bool) error { return nil },
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.runtime.Shutdown(context.WithoutCancel(t.Context())) })
	s.catalog = s.catalogue()
	s.harness = newLifecycle(t, s.catalog, s.runtime, &mocks.MockGraph{})
	require.NoError(t, s.runtime.MarkReady(t.Context(), row))
	require.NoError(t, s.runtime.BeginExecution(t.Context(), row, domain.MethodExecute, nil))
	return s
}

func (s *server) current(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return s.arrow.Load(), nil
}

func (s *server) isStaged() bool {
	return s.arrow.Load().Netbridge[0].Protocol == netbridge.ProtocolUDP
}

func (s *server) catalogue() *mocks.MockArrow {
	return &mocks.MockArrow{
		GetFn: s.current,
		CheckAvailableFn: func(context.Context, domain.Namespace) (*domain.Available, error) {
			return &domain.Available{Ref: "v2", Commit: "c2"}, nil
		},
		FetchTargetFn: func(_ context.Context, _ domain.Namespace, release domain.Available, _ *manifest.Fetched) (manifest.Fetched, error) {
			return manifest.Fetched{Arrow: serving(netbridge.ProtocolUDP), Release: release}, nil
		},
		StageTargetFn: func(_ context.Context, _ domain.Namespace, target manifest.Fetched) (*domain.Arrow, error) {
			s.arrow.Store(target.Arrow)
			return target.Arrow, nil
		},
	}
}

func (s *server) run(
	_ context.Context,
	asked wizard.RunRequest,
) wizard.Execution {
	if asked.Method == domain.MethodExecute {
		return s.program
	}
	if asked.Method == domain.MethodStop {
		s.program.End(domainRuntime.ExecutionOutcomeCancelled)
	}
	return engineMocks.NewDoneExecution(domainRuntime.ExecutionOutcomeSuccess)
}
