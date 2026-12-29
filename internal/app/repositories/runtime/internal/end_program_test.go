package runtimeinternal_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestEndProgram_NamesTheRunThatTheRowKnows(
	t *testing.T,
) {
	run := domainRuntime.Execution{ID: "run", PID: 42, StartedAt: "1/1"}
	testCases := map[string]struct {
		row  *domainRuntime.Execution
		want []string
	}{
		"its own":            {row: &run, want: []string{"run"}},
		"the one it stops":   {row: &domainRuntime.Execution{ID: "stop", PID: 7, Stopping: &run}, want: []string{"run"}},
		"a row without runs": {},
	}
	for name, tc := range testCases {
		t.Run(name, func(
			t *testing.T,
		) {
			var ended []string
			w := &mocks.Wizard{EndProgramFn: func(_ context.Context, _ domain.Namespace, runID string, pid int, startedAt string) error {
				ended = append(ended, runID)
				assert.Equal(t, 42, pid)
				assert.Equal(t, "1/1", startedAt)
				return nil
			}}

			require.NoError(t, runtimeinternal.EndProgram(context.Background(), w, domainRuntime.ArrowRuntime{Execution: tc.row}))

			assert.Equal(t, tc.want, ended)
		})
	}
}
