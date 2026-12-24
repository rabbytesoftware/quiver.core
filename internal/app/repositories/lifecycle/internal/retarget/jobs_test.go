package retarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (w *world) Find(
	_ context.Context,
	ns domain.Namespace,
) (downloadjob.Job, bool, error) {
	job, isWaiting := w.waiting[ns]
	return job, isWaiting, w.failing["jobs"]
}

func (w *world) RecordFailure(
	_ context.Context,
	_ string,
	reason error,
) error {
	w.reasons = append(w.reasons, reason)
	return w.call("record failure")
}

func (w *world) AwaitClosing(
	_ context.Context,
	_ string,
	app domain.Namespace,
) error {
	w.waitsFor = app
	return w.failing["await closing"]
}

func (w *world) EndWait(
	context.Context,
	string,
) error {
	w.waitsFor = ""
	return w.failing["end wait"]
}

func withAnInstall(
	w *world,
) {
	w.waiting = map[domain.Namespace]downloadjob.Job{stable: {Verb: downloadjob.VerbInstall}}
}

func spoiling(
	w *world,
	spoil func(
		w *world,
	),
) func() {
	return func() { spoil(w) }
}

func TestRename_AnInstallCameInBetween_IsRefused(
	t *testing.T,
) {
	for name, tt := range map[string]struct {
		spoil func(
			w *world,
		)
		want error
	}{
		"it waits":         {withAnInstall, apperrors.ErrStateViolation},
		"it can't be told": {failingAt("jobs"), assert.AnError},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{}
			r := w.retarget()
			job, _, err := r.Plan(t.Context(), switchJob())
			require.NoError(t, err)
			w.names.onTake = spoiling(w, tt.spoil)

			require.ErrorIs(t, r.Rename(t.Context(), job), tt.want)

			assert.Empty(t, w.calls)
			assert.True(t, w.names.areFree())
		})
	}
}
