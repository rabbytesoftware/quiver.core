package bracket

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const rollingRow = domain.Namespace("github.com/char2cs/crowbar@nightly-latest")

func rollingTarget() domain.Available {
	return domain.Available{Ref: "nightly-latest", Commit: "c2"}
}

// callLog records the order the bracket's steps run in.
type callLog struct {
	mu    sync.Mutex
	calls []string
}

func (l *callLog) add(call string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, call)
}

func (l *callLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.calls...)
}

type bracketFixture struct {
	log       *callLog
	arrow     *mocks.MockArrow
	runtime   *mocks.MockRuntime
	graph     *mocks.MockGraph
	state     domain.ArrowState
	available *domain.Available
	stateMu   sync.Mutex
	begunWith map[string]string
	restored  []bool
}

func newBracketFixture(
	state domain.ArrowState,
	available *domain.Available,
) *bracketFixture {
	f := &bracketFixture{log: &callLog{}, state: state, available: available}
	f.arrow = &mocks.MockArrow{
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
		CheckAvailableFn: func(context.Context, domain.Namespace) (*domain.Available, error) {
			f.log.add("check available")
			return f.available, nil
		},
	}
	f.arrow.StageTargetFn = f.stage
	f.runtime = &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			return f.currentState(), nil
		},
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: ns, State: f.currentState()}, nil
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ch := make(chan domainRuntime.ArrowRuntime, 1)
			ch <- domainRuntime.ArrowRuntime{}
			return ch, func() {}, nil
		},
		BeginStopFn: func(context.Context, domain.Namespace) error {
			f.log.add("stop")
			f.setState(domain.ArrowStateReady)
			return nil
		},
		SettlePortsFn: func(context.Context, domain.Namespace) error {
			f.log.add("settle ports")
			return nil
		},
		BeginUpdateFn: func(_ context.Context, order domainRuntime.RunOrder) error {
			f.log.add("begin update")
			f.begunWith = order.Variables
			return nil
		},
	}
	f.graph = &mocks.MockGraph{}
	return f
}

func (f *bracketFixture) stage(
	ctx context.Context,
	_ domain.Namespace,
	target manifest.Fetched,
) (*domain.Arrow, error) {
	if target.Filename != mocks.InstalledFilename {
		f.log.add("stage " + target.Release.Commit)
		return target.Arrow, nil
	}
	f.log.add("restore " + target.Release.Commit)
	f.restored = append(f.restored, ctx.Err() == nil)
	return target.Arrow, nil
}

func (f *bracketFixture) currentState() domain.ArrowState {
	f.stateMu.Lock()
	defer f.stateMu.Unlock()
	return f.state
}

func (f *bracketFixture) setState(state domain.ArrowState) {
	f.stateMu.Lock()
	defer f.stateMu.Unlock()
	f.state = state
}

func (f *bracketFixture) usecase() *harness {
	return newUC(f.arrow, f.runtime, f.graph)
}

func updateEnded(ns domain.Namespace, outcome domainRuntime.ExecutionOutcome) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:        ns,
		LastReturn: &domainRuntime.Return{Method: domain.MethodUpdate, Outcome: outcome},
	}
}

func commitFixture(
	unmoved bool,
	unmovedErr error,
) (*mocks.MockArrow, *mocks.MockRuntime, *callLog) {
	log := &callLog{}
	a := &mocks.MockArrow{
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns, Resolved: domain.Resolved{Ref: "nightly-latest", Commit: "c1"}}, nil
		},
		TargetUnmovedFn: func(_ context.Context, _ domain.Namespace, target domain.Available) (bool, error) {
			log.add("re-resolve " + target.Commit)
			return unmoved, unmovedErr
		},
		AdvanceFn: func(
			_ context.Context,
			_ domain.Namespace,
			target domain.Available,
			_ *manifest.Fetched,
		) error {
			log.add("advance " + target.Commit)
			return nil
		},
		StageTargetFn: func(_ context.Context, _ domain.Namespace, target manifest.Fetched) (*domain.Arrow, error) {
			log.add("restore " + target.Release.Commit)
			return target.Arrow, nil
		},
	}
	rt := &mocks.MockRuntime{
		ReconcileVersionBadgeFn: func(context.Context, domain.Namespace) error {
			log.add("reconcile badge")
			return nil
		},
	}
	return a, rt, log
}

// endedWith answers ListenEnded with one finished execution of outcome.
func endedWith(
	outcome domainRuntime.ExecutionOutcome,
) func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	return func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		ch := make(chan domainRuntime.ArrowRuntime, 1)
		ch <- domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{Outcome: outcome}}
		return ch, func() {}, nil
	}
}

func installedAtC1(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return &domain.Arrow{Namespace: ns, Resolved: domain.Resolved{Ref: "nightly-latest", Commit: "c1"}}, nil
}

func adding(
	edge domain.DependencyEdge,
) func(
	current *domain.Arrow,
	target *domain.Arrow,
) models.DepDiff {
	return func(
		*domain.Arrow,
		*domain.Arrow,
	) models.DepDiff {
		return models.DepDiff{Added: []domain.DependencyEdge{edge}}
	}
}
