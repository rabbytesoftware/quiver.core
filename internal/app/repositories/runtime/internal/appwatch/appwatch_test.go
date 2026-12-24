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
)

const (
	blender = domain.Namespace("github.com/user/blender@stable")
	nightly = domain.Namespace("github.com/user/blender@nightly")
)

var app = domainRuntime.ProcessID{PID: 7710, Birth: "1"}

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

func (s *shop) FindWorkDir(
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
	return wizardPkg.Detection{Namespace: ns, Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: app}}}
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
			assert.Equal(t, &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: app}}, got.Process)
			assert.Equal(t, app, got.Execution.ProcessID)
			assert.Equal(t, [][]wizardPkg.DetectRequest{{{
				Namespace: blender, WorkDir: "/work/stable", Desktop: desktop(),
			}}}, s.asked)
		})
	}
}

func TestLookForApps_CannotLook_AsksNothing(
	t *testing.T,
) {
	tests := map[string]func(s *shop){
		"no list": func(
			s *shop,
		) {
			s.listed = assert.AnError
		},
		"turned off": func(
			s *shop,
		) {
			s.ticks = nil
		},
	}

	for name, prepare := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			s := newShop(t, resting(blender, domain.ArrowStateReady))
			prepare(s)

			s.LookForApps(t.Context())

			assert.Empty(t, s.asked)
		})
	}
}

func TestWatchApps_LooksAtOnceAndOnEveryTick(
	t *testing.T,
) {
	s := newShop(t, resting(blender, domain.ArrowStateReady))

	s.WatchApps(t.Context())
	s.WatchApps(t.Context())
	s.ticking <- time.Time{}
	s.ticking <- time.Time{}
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

func stateOf(
	t *testing.T,
	s *shop,
	ns domain.Namespace,
) domain.ArrowState {
	t.Helper()
	row, err := s.ax.Get(t.Context(), ns.String())
	require.NoError(t, err)
	return row.State
}

func TestLeaveApps_LooksOnceMoreAndThenLeavesThemAlone(
	t *testing.T,
) {
	s := newShop(t, resting(blender, domain.ArrowStateReady), resting(nightly, domain.ArrowStateReady))

	letBack := s.LeaveApps(t.Context(), blender, nightly)
	s.found = []wizardPkg.Detection{{Namespace: blender, Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: app}}}}
	s.LookForApps(t.Context())
	whileLeft, asked := stateOf(t, s, blender), len(s.asked)
	letBack()
	letBack()
	s.LookForApps(t.Context())

	assert.Equal(t, domain.ArrowStateReady, whileLeft)
	assert.Equal(t, 1, asked, "it looked when it was asked to leave them")
	assert.Equal(t, domain.ArrowStateRunning, stateOf(t, s, blender))
	assert.Empty(t, s.left)
}
