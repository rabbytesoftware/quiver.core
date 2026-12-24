package appwatch

import (
	"context"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	blender = domain.Namespace("github.com/user/blender@stable")
	nightly = domain.Namespace("github.com/user/blender@nightly")
	appPID  = 7710
)

var openedAt = time.Date(2026, 12, 23, 14, 2, 11, 0, time.UTC)

type seededRow struct {
	row domainRuntime.ArrowRuntime
}

func (c seededRow) AggregateID() string {
	return c.row.Ref.String()
}

func (c seededRow) EventName() string {
	return "runtime.seeded." + c.row.Ref.String()
}

func (c seededRow) ShouldSnapshot() bool {
	return true
}

func (c seededRow) Validate(
	_ *domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (c seededRow) EmitEvent(
	_ *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return c.row
}

type shop struct {
	*appWatch
	ax      asynx.Asynx[domainRuntime.ArrowRuntime]
	views   []models.ArrowView
	listed  error
	folder  error
	failed  error
	found   []wizardPkg.Detection
	asked   [][]wizardPkg.DetectRequest
	ticking chan time.Time
	stopped bool
}

func (s *shop) Detect(
	_ context.Context,
	requests []wizardPkg.DetectRequest,
) ([]wizardPkg.Detection, error) {
	s.asked = append(s.asked, requests)
	found := append([]wizardPkg.Detection(nil), s.found...)
	return found, s.failed
}

func (s *shop) WorkDir(
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	return "/work/" + ns.Ref(), s.folder
}

func newShop(
	t *testing.T,
	rows ...domainRuntime.ArrowRuntime,
) *shop {
	t.Helper()
	s := &shop{ax: newRuntimes(t), ticking: make(chan time.Time)}
	for _, row := range rows {
		_, err := s.ax.SendWait(t.Context(), seededRow{row: row})
		require.NoError(t, err)
		s.views = append(s.views, viewOf(row.Ref, desktop()))
	}
	list := func(
		context.Context,
	) ([]models.ArrowView, error) {
		return s.views, s.listed
	}
	ticks := func() (<-chan time.Time, func()) {
		return s.ticking, func() { s.stopped = true }
	}
	s.appWatch = New(s.ax, s, s, list, domain.OSDarwinARM64, ticks).(*appWatch)
	return s
}

func newRuntimes(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	events, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	snapshots, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(events).
		WithSnapshotStore(snapshots).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func desktop() []domain.ExposeEntry {
	return []domain.ExposeEntry{{Name: "Blender", Path: "Blender.app"}}
}

func viewOf(
	ns domain.Namespace,
	entries []domain.ExposeEntry,
) models.ArrowView {
	targets := map[domain.OS]domain.Target{domain.OSDarwinARM64: {Expose: domain.Expose{Desktop: entries}}}
	return models.ArrowView{Versions: []models.VersionView{{Namespace: ns, Metadata: domain.Arrow{Targets: targets}}}}
}

func resting(
	ns domain.Namespace,
	state domain.ArrowState,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{Ref: ns, State: state}
}

func (s *shop) row(
	t *testing.T,
	ns domain.Namespace,
) domainRuntime.ArrowRuntime {
	t.Helper()
	rt, err := s.ax.Get(t.Context(), ns.String())
	require.NoError(t, err)
	return rt
}

func opened(
	ns domain.Namespace,
) wizardPkg.Detection {
	return wizardPkg.Detection{Namespace: ns, PID: appPID, StartedAt: openedAt}
}

func TestLookForApps_AppIsOpen_TheArrowRunsWithIt(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateOutdated, domain.ArrowStateDetached} {
		t.Run(string(state), func(
			t *testing.T,
		) {
			s := newShop(t, resting(blender, state))
			s.found = []wizardPkg.Detection{opened(blender)}

			s.LookForApps(t.Context())

			got := s.row(t, blender)
			assert.Equal(t, domain.ArrowStateRunning, got.State)
			assert.Equal(t, &domainRuntime.Process{PID: appPID, StartedAt: openedAt}, got.Process)
			assert.Equal(t, appPID, got.Execution.PID)
			assert.Equal(t, [][]wizardPkg.DetectRequest{{{
				Namespace: blender, WorkDir: "/work/stable", Desktop: desktop(),
			}}}, s.asked)
		})
	}
}

func TestLookForApps_NobodyToLookFor_AsksNothing(
	t *testing.T,
) {
	missing := resting(blender, domain.ArrowStateOutdated)
	missing.PendingDepSync = &domainRuntime.DepSyncInfo{}
	tests := map[string]func(t *testing.T) *shop{
		"not installed": func(
			t *testing.T,
		) *shop {
			return newShop(t, resting(blender, domain.ArrowStateAbsent))
		},
		"already running": func(
			t *testing.T,
		) *shop {
			return newShop(t, resting(blender, domain.ArrowStateRunning))
		},
		"dependencies missing": func(
			t *testing.T,
		) *shop {
			return newShop(t, missing)
		},
		"no desktop app": func(
			t *testing.T,
		) *shop {
			s := newShop(t, resting(blender, domain.ArrowStateReady))
			s.views = []models.ArrowView{viewOf(blender, nil)}
			return s
		},
		"no runtime": func(
			t *testing.T,
		) *shop {
			s := newShop(t)
			s.views = []models.ArrowView{viewOf(blender, desktop())}
			return s
		},
		"no list": func(
			t *testing.T,
		) *shop {
			s := newShop(t, resting(blender, domain.ArrowStateReady))
			s.listed = assert.AnError
			return s
		},
		"no folder": func(
			t *testing.T,
		) *shop {
			s := newShop(t, resting(blender, domain.ArrowStateReady))
			s.folder = assert.AnError
			return s
		},
		"turned off": func(
			t *testing.T,
		) *shop {
			s := newShop(t, resting(blender, domain.ArrowStateReady))
			s.ticks = nil
			return s
		},
	}

	for name, prepare := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			s := prepare(t)

			s.LookForApps(t.Context())

			assert.Empty(t, s.asked)
		})
	}
}

func TestLookForApps_ProgramsCannotBeListed_LeavesTheRow(
	t *testing.T,
) {
	s := newShop(t, resting(blender, domain.ArrowStateReady))
	s.failed = assert.AnError

	s.LookForApps(t.Context())

	assert.Equal(t, resting(blender, domain.ArrowStateReady), s.row(t, blender))
}

func TestLookForApps_JustStoppedApp_IsLeftOnePassToQuit(
	t *testing.T,
) {
	row := resting(blender, domain.ArrowStateReady)
	row.Process = &domainRuntime.Process{PID: appPID, StartedAt: openedAt}
	s := newShop(t, row)
	s.found = []wizardPkg.Detection{opened(blender)}

	s.LookForApps(t.Context())
	first := s.row(t, blender).State
	s.LookForApps(t.Context())

	assert.Equal(t, domain.ArrowStateReady, first)
	assert.Equal(t, domain.ArrowStateRunning, s.row(t, blender).State)
}

func TestLookForApps_AnotherVersionRunsIt_LeavesThisOne(
	t *testing.T,
) {
	running := resting(blender, domain.ArrowStateRunning)
	byStep := running
	byStep.Process = &domainRuntime.Process{PID: appPID, StartedAt: openedAt}
	tests := map[string]struct {
		running domainRuntime.ArrowRuntime
		found   []wizardPkg.Detection
	}{
		"both would find it":      {running, []wizardPkg.Detection{opened(nightly), opened(blender)}},
		"it is the known process": {byStep, []wizardPkg.Detection{opened(nightly)}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			s := newShop(t, tc.running, resting(nightly, domain.ArrowStateReady))
			s.found = tc.found

			s.LookForApps(t.Context())

			assert.Equal(t, domain.ArrowStateReady, s.row(t, nightly).State)
		})
	}
}

func TestLookForApps_TwoRestingVersions_OnlyOneRuns(
	t *testing.T,
) {
	s := newShop(t, resting(blender, domain.ArrowStateReady), resting(nightly, domain.ArrowStateReady))
	s.found = []wizardPkg.Detection{opened(blender), opened(nightly)}

	s.LookForApps(t.Context())

	assert.Equal(t, domain.ArrowStateRunning, s.row(t, blender).State)
	assert.Equal(t, domain.ArrowStateReady, s.row(t, nightly).State)
}

func TestLookForApps_StartedMeanwhile_LeavesTheRow(
	t *testing.T,
) {
	s := newShop(t, resting(blender, domain.ArrowStateReady))
	starting := resting(blender, domain.ArrowStateRunning)
	starting.Execution = &domainRuntime.Execution{ID: "mine", Method: domain.MethodExecute}
	s.detector = &mocks.Wizard{DetectFn: func(
		ctx context.Context,
		_ []wizardPkg.DetectRequest,
	) ([]wizardPkg.Detection, error) {
		_, err := s.ax.SendWait(ctx, seededRow{row: starting})
		return []wizardPkg.Detection{opened(blender)}, err
	}}

	s.LookForApps(t.Context())

	assert.Equal(t, starting, s.row(t, blender))
}

func TestWatchApps_LooksAtOnceAndOnEveryTick(
	t *testing.T,
) {
	s := newShop(t, resting(blender, domain.ArrowStateReady))

	s.WatchApps(t.Context())
	s.WatchApps(t.Context())
	s.ticking <- openedAt
	s.ticking <- openedAt
	s.StopWatchingApps(t.Context())

	assert.GreaterOrEqual(t, len(s.asked), 2)
	assert.LessOrEqual(t, len(s.asked), 3)
	assert.True(t, s.stopped)
}

func TestWatchApps_TurnedOff_StartsNothing(
	t *testing.T,
) {
	s := newShop(t, resting(blender, domain.ArrowStateReady))
	s.ticks = nil

	s.WatchApps(t.Context())
	s.StopWatchingApps(t.Context())

	assert.Empty(t, s.asked)
	assert.False(t, s.stopped)
}
