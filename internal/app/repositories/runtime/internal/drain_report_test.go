package runtimeinternal

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func TestDrainReport_Observe(
	t *testing.T,
) {
	testCases := []struct {
		name string
		evt  wizardPkg.Event
		want drainReport
	}{
		{name: "a step that is done, whatever it says", evt: wizardPkg.Event{Kind: wizardPkg.EventKindStepCompleted, Err: wizardPkg.ErrChecksumMismatch}},
		{name: "a step that is done", evt: wizardPkg.Event{Kind: wizardPkg.EventKindStepCompleted}},
		{name: "a step that failed", evt: wizardPkg.Event{Kind: wizardPkg.EventKindStepFailed, Err: errors.New("exit 1")}},
		{
			name: "a file that isn't the one named",
			evt:  wizardPkg.Event{Kind: wizardPkg.EventKindStepFailed, Err: fmt.Errorf("fetch: %w", wizardPkg.ErrChecksumMismatch)},
			want: drainReport{checksumMismatch: true},
		},
		{
			name: "a start without an app",
			evt:  wizardPkg.Event{Kind: wizardPkg.EventKindStepFailed, Err: fmt.Errorf("start: %w", wizardPkg.ErrNoApp)},
			want: drainReport{foundNoApp: true},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var report drainReport

			report.observe(tc.evt)

			assert.Equal(t, tc.want, report)
		})
	}
}
