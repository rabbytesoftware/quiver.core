package wizard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type stoppable struct {
	wizard  *wizard
	run     Execution
	owner   string
	workDir string
}

func executeAHeldDownload(
	t *testing.T,
	isBehindAnother bool,
) *stoppable {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write([]byte("01234"))
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	w := newTestWizard(t).(*wizard)
	if isBehindAnother {
		w.downloads.Join("another")
	}
	req := newTestReq(domainstep.NewFetchStep("fetch", server.URL, "tool", "", "", false), domainstep.NewRunStep("run", "exit 1", false, "", true))
	req.Method, req.ID, req.WorkDir = domain.MethodExecute, "run-1", t.TempDir()
	s := &stoppable{wizard: w, run: w.Start(context.Background(), req), owner: req.Namespace.String(), workDir: req.WorkDir}
	s.awaitProgress()
	return s
}

func (s *stoppable) awaitProgress() {
	for ev := range s.run.Events() {
		if ev.Kind == EventKindStepProgress {
			return
		}
	}
}

func TestStop_EndsTheDownloadOfItsRun(
	t *testing.T,
) {
	testCases := []struct {
		name            string
		isBehindAnother bool
		isPaused        bool
		state           string
		left            int
	}{
		{name: "that loads from a silent server", state: "loading", left: 2},
		{name: "that is paused", isPaused: true, state: "paused", left: 2},
		{name: "that waits", isBehindAnother: true, state: "waiting"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			s := executeAHeldDownload(t, tc.isBehindAnother)
			if tc.isPaused {
				require.NoError(t, s.wizard.Downloads().Change(s.owner, fns.Change{Paused: new(true)}))
				s.awaitProgress()
			}
			turn, _ := s.wizard.Downloads().TurnOf(s.owner)
			require.Equal(t, tc.state, string(turn.State))
			stop := newTestReq()
			stop.Method, stop.Stops = domain.MethodStop, "run-1"

			stopped := collectEvents(s.wizard.Start(context.Background(), stop))

			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, stopped.Outcome)
			assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, collectEvents(s.run).Outcome)
			_, isInLine := s.wizard.Downloads().TurnOf(s.owner)
			assert.False(t, isInLine)
			entries, err := os.ReadDir(s.workDir)
			require.NoError(t, err)
			assert.Len(t, entries, tc.left)
		})
	}
}
