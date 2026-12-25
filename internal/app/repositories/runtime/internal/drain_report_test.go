package runtimeinternal

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func TestDrainReport_ObservesAChecksumThatIsWrong(
	t *testing.T,
) {
	mismatch := fmt.Errorf("fetch: %w", wizardPkg.ErrChecksumMismatch)
	tests := map[string]struct {
		event wizardPkg.Event
		want  drainReport
	}{
		"a step that failed by it":    {wizardPkg.Event{Kind: wizardPkg.EventKindStepFailed, Err: mismatch}, drainReport{checksumMismatch: true}},
		"a step that failed of other": {wizardPkg.Event{Kind: wizardPkg.EventKindStepFailed, Err: assert.AnError}, drainReport{}},
		"a step that went on":         {wizardPkg.Event{Kind: wizardPkg.EventKindStepCompleted, Err: mismatch}, drainReport{}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			report := drainReport{}

			report.observe(tt.event)

			assert.Equal(t, tt.want, report)
		})
	}
}
