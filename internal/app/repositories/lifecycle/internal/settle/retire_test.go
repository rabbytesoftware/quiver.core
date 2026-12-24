package settle

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	gained  = domain.Namespace("github.com/user/new@v1")
	dropped = domain.Namespace("github.com/user/old@v1")
)

type droppingFixture struct {
	arrow   *mocks.MockArrow
	runtime *mocks.MockRuntime
	log     *callLog
	settled [][]domain.Namespace
}

func newDroppingFixture(
	broken map[string]error,
) *droppingFixture {
	arrow, runtime, log := commitFixture(true, broken["moved"])
	f := &droppingFixture{arrow: arrow, runtime: runtime, log: log}
	get := arrow.GetFn
	arrow.GetFn = func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		if ns == rollingRow && broken["row"] != nil {
			return nil, broken["row"]
		}
		return get(ctx, ns)
	}
	runtime.GetRuntimeFn = func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		pending := &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{gained, dropped}}
		return &domainRuntime.ArrowRuntime{Ref: ns, PendingDepSync: pending}, broken["runtime"]
	}
	runtime.GetStateFn = func(context.Context, domain.Namespace) (domain.ArrowState, error) {
		return domain.ArrowStateReady, nil
	}
	runtime.BeginUninstallFn = func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
		log.add("uninstall " + ns.String())
		return broken[ns.String()]
	}
	runtime.SettleDepSyncFn = func(_ context.Context, _ domain.Namespace, left []domain.Namespace) error {
		f.settled = append(f.settled, left)
		return broken["settle"]
	}
	return f
}

func TestRetireDropped_OnlyOnceTheRowIsSettled(
	t *testing.T,
) {
	broken := errors.New("disk full")
	uninstalls := []string{"uninstall " + gained.String(), "uninstall " + dropped.String()}
	tests := []struct {
		name    string
		broken  map[string]error
		log     []string
		settled [][]domain.Namespace
	}{
		{
			name:    "the update is in place",
			log:     append([]string{"re-resolve c2", "advance c2"}, append(uninstalls, "reconcile badge")...),
			settled: [][]domain.Namespace{{}},
		},
		{
			name:    "the old version is back",
			broken:  map[string]error{"moved": broken},
			log:     append([]string{"re-resolve c2", "restore c1"}, append(uninstalls, "reconcile badge")...),
			settled: [][]domain.Namespace{{}},
		},
		{
			name:   "the old version can't be put back",
			broken: map[string]error{"moved": broken, "row": broken},
			log:    []string{"re-resolve c2", "reconcile badge"},
		},
		{
			name:   "what it touched can't be read",
			broken: map[string]error{"runtime": broken},
			log:    []string{"re-resolve c2", "advance c2", "reconcile badge"},
		},
		{
			name:    "one can't be taken away",
			broken:  map[string]error{gained.String(): broken},
			log:     append([]string{"re-resolve c2", "advance c2"}, append(uninstalls, "reconcile badge")...),
			settled: [][]domain.Namespace{{gained}},
		},
		{
			name:    "the end can't be recorded",
			broken:  map[string]error{"settle": broken},
			log:     append([]string{"re-resolve c2", "advance c2"}, append(uninstalls, "reconcile badge")...),
			settled: [][]domain.Namespace{{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newDroppingFixture(tt.broken)
			uc := newUC(f.arrow, f.runtime, &mocks.MockGraph{})
			uc.targets.Put(rollingRow, rollingTarget())

			uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeSuccess))

			assert.Equal(t, tt.log, f.log.all())
			assert.Equal(t, tt.settled, f.settled)
		})
	}
}

func TestRetireDropped_AfterAnUpdateThatNeverBegan(
	t *testing.T,
) {
	f := newDroppingFixture(nil)
	uc := newUC(f.arrow, f.runtime, &mocks.MockGraph{})

	uc.settler.RestoreAbandoned(context.Background(), rollingRow)

	assert.Equal(t, []string{
		"restore c1",
		"uninstall " + gained.String(),
		"uninstall " + dropped.String(),
		"reconcile badge",
	}, f.log.all())
	assert.Equal(t, [][]domain.Namespace{{}}, f.settled)
}
