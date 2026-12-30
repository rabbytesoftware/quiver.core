package wizard

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestReadOutput_WhileADownloadWaitsIsPausedAndIsEnded(
	t *testing.T,
) {
	testCases := []struct {
		name string
		end  func(s *stoppable) error
	}{
		{name: "stopped", end: func(s *stoppable) error {
			stop := newTestReq()
			stop.Method, stop.Stops = domain.MethodStop, "run-1"
			collectEvents(s.wizard.Start(context.Background(), stop))
			return nil
		}},
		{name: "cancelled", end: func(s *stoppable) error { return s.wizard.Downloads().Cancel(s.owner) }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			w := newTestWizard(t).(*wizard)
			w.downloads.Join("another")
			req := newTestReq(
				domainstep.NewRunStep("before", "echo before", false, "", true),
				domainstep.NewFetchStep("fetch", "http://127.0.0.1:1", "tool", "", "", false),
				domainstep.NewRunStep("after", "echo after", false, "", true),
			)
			req.Method, req.ID, req.WorkDir = domain.MethodExecute, "run-1", t.TempDir()
			s := &stoppable{wizard: w, run: w.Start(context.Background(), req), owner: req.Namespace.String(), workDir: req.WorkDir}
			s.awaitProgress()
			query := OutputQuery{Namespace: req.Namespace, Method: req.Method}

			waiting, err := w.ReadOutput(t.Context(), query)
			require.NoError(t, err)
			require.NoError(t, w.Downloads().Change(s.owner, fns.Change{Paused: new(true)}))
			paused, err := w.ReadOutput(t.Context(), query)
			require.NoError(t, err)
			require.NoError(t, tc.end(s))
			query.Since, query.Wait = paused.Next, true
			ended, err := w.ReadOutput(t.Context(), query)

			require.NoError(t, err)
			assert.Contains(t, waiting.Text, "before")
			assert.True(t, waiting.Running)
			assert.Equal(t, waiting, paused)
			assert.Equal(t, domainRuntime.Output{ExecutionID: "run-1", Next: paused.Next}, ended)
		})
	}
}
