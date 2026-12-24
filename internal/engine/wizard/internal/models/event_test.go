package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

func TestWriters_AreAllTheEventNames(
	t *testing.T,
) {
	first, now, theirs := domainRuntime.ProcessID{PID: 1, Birth: "a"}, domainRuntime.ProcessID{PID: 2, Birth: "b"}, domainRuntime.ProcessID{PID: 3, Birth: "c"}
	moved := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: now, First: first, Spared: []domainRuntime.ProcessID{theirs}}}

	tests := map[string]struct {
		event models.Event
		want  []domainRuntime.ProcessID
	}{
		"another process carries on": {models.Event{Kind: models.EventKindPID, Process: moved}, []domainRuntime.ProcessID{first, now, theirs}},
		"some are left":              {models.Event{Kind: models.EventKindLeft, Left: []domainRuntime.ProcessID{now, theirs}}, []domainRuntime.ProcessID{now, theirs}},
		"nobody is named":            {models.Event{Kind: models.EventKindStepStarted}, nil},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.ElementsMatch(t, tc.want, tc.event.Writers())
		})
	}
}
