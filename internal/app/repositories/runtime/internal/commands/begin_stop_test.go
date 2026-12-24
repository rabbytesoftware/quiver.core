package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestBeginStop_EmitEvent_Variables(
	t *testing.T,
) {
	running := map[string]string{"PORT": "7777"}
	resolved := map[string]string{"PORT": "7777", "WORKDIR": "/w"}
	tests := []struct {
		name  string
		given map[string]string
		want  map[string]string
	}{
		{name: "its own", given: resolved, want: resolved},
		{name: "none, so those of the run it stops", want: running},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ns := testNs()
			current := &domainRuntime.ArrowRuntime{
				Ref:       ns,
				State:     domain.ArrowStateRunning,
				Execution: &domainRuntime.Execution{ID: "run", PID: 7, Variables: running},
			}

			got := runtimecmds.BeginStop{Namespace: ns, ExecutionID: "stop", Variables: tt.given}.EmitEvent(current)

			want := domainRuntime.ArrowRuntime{
				Ref:   ns,
				State: domain.ArrowStateStopping,
				Execution: &domainRuntime.Execution{
					ID:        "stop",
					Method:    domain.MethodStop,
					Steps:     []domainRuntime.StepProgress{},
					Variables: tt.want,
					PID:       7,
				},
			}
			assert.Equal(t, want, got)
		})
	}
}
