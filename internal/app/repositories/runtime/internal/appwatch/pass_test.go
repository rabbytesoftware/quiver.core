package appwatch

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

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
		"no folder": func(
			t *testing.T,
		) *shop {
			s := newShop(t, resting(blender, domain.ArrowStateReady))
			s.folder = assert.AnError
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
