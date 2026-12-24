package runtimeinternal

import (
	"errors"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type drainReport struct {
	superseded       bool
	checksumMismatch bool
	surfaceReleased  bool
	goesOn           bool
	unended          domainRuntime.Processes
}

func (r *drainReport) observe(
	evt wizardPkg.Event,
) {
	if evt.Kind == wizardPkg.EventKindUnended {
		r.unended = r.unended.With(evt.Process)
	}
	if evt.Kind != wizardPkg.EventKindStepFailed {
		return
	}
	if errors.Is(evt.Err, wizardPkg.ErrChecksumMismatch) {
		r.checksumMismatch = true
	}
}
