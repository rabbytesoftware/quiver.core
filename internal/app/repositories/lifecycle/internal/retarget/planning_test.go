package retarget

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func inState(
	state domain.ArrowState,
) func(
	w *world,
) {
	return func(w *world) { w.runtimes[stable].State = state }
}

func failingAt(
	name string,
) func(
	w *world,
) {
	return func(w *world) { w.failing[name] = assert.AnError }
}

type refusal struct {
	name  string
	spoil func(
		w *world,
	)
	code string
}

func refusals() []refusal {
	return []refusal{
		{"it runs", inState(domain.ArrowStateRunning), "arrow_running"},
		{"it stops", inState(domain.ArrowStateStopping), "arrow_running"},
		{"it drains", inState(domain.ArrowStateDraining), "arrow_running"},
		{"it outlived its Core", inState(domain.ArrowStateDetached), "arrow_running"},
		{"it installs", inState(domain.ArrowStateInstalling), "state_violation"},
		{"it updates", inState(domain.ArrowStateUpdating), "state_violation"},
		{"it uninstalls", inState(domain.ArrowStateUninstalling), "state_violation"},
		{"its update isn't settled", func(w *world) { w.isSettling = true }, "state_violation"},
		{
			"a method runs beside it",
			func(w *world) { w.runtimes[stable].SideRun = &domainRuntime.Execution{Method: "backup"} },
			"method_running",
		},
		{"another arrow names this version", func(w *world) { w.needing = []domain.Namespace{shop} }, "version_needed"},
		{"the new name is in the library", func(w *world) { w.rows[nightly] = &domain.Arrow{Namespace: nightly} }, "already_exists"},
		{"a value is missing", func(w *world) { w.failing["prepare"] = apperrors.ErrMissingVariable }, "missing_variable"},
		{"the new version needs itself", func(w *world) { w.failing["compare"] = apperrors.ErrInvalidManifest }, "invalid_manifest"},
		{"the runtime can't be read", failingAt("runtime"), "internal"},
		{"the dependents can't be read", failingAt("dependents"), "internal"},
		{"the library can't be read", failingAt("exists"), "internal"},
		{"the row can't be read", failingAt("get"), "internal"},
	}
}

func TestPlan_Refusals(
	t *testing.T,
) {
	for _, tt := range refusals() {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld()
			tt.spoil(w)

			_, _, err := w.retarget().Plan(t.Context(), switchJob())

			code, _, _ := apperrors.Describe(err)
			assert.Equal(t, tt.code, code)
			assert.Empty(t, w.calls)
		})
	}
}

func TestCarryOut_ARefusalThatCameWhileTheJobWaited_TouchesNothing(
	t *testing.T,
) {
	for _, tt := range refusals() {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld()
			r := w.retarget()
			job, isInstalled, err := r.Plan(t.Context(), switchJob())
			require.NoError(t, err)
			require.True(t, isInstalled)
			tt.spoil(w)

			err = r.CarryOut(t.Context(), job)

			code, _, _ := apperrors.Describe(err)
			assert.Equal(t, tt.code, code)
			assert.Equal(t, []string{"look for apps", "badge stable"}, w.calls)
			assert.True(t, w.names.areFree())
		})
	}
}
